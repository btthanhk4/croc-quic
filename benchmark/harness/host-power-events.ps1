# Export the Windows power events that matter to a benchmark run in the WSL
# lab: power source changes (Kernel-Power 105, with AcOnline) and Modern
# Standby entry and exit (Kernel-Power 506, 507). analyze.py leaves out every
# run that overlaps a time on battery or in standby.
#
#   powershell -ExecutionPolicy Bypass -File benchmark\harness\host-power-events.ps1 `
#       -Since 2026-12-14T10:00:00Z [-Until 2026-12-14T20:00:00Z]
#
# Writes benchmark/results/host/power-events-<since>-<until>.json (UTC).
param(
    [Parameter(Mandatory = $true)][string]$Since,
    [string]$Until = ""
)
$ErrorActionPreference = "Stop"
$sinceUtc = [datetime]::Parse($Since, [Globalization.CultureInfo]::InvariantCulture,
    [Globalization.DateTimeStyles]::AdjustToUniversal -bor [Globalization.DateTimeStyles]::AssumeUniversal)
if ($Until -eq "") {
    $untilUtc = [datetime]::UtcNow
} else {
    $untilUtc = [datetime]::Parse($Until, [Globalization.CultureInfo]::InvariantCulture,
        [Globalization.DateTimeStyles]::AdjustToUniversal -bor [Globalization.DateTimeStyles]::AssumeUniversal)
}
$filter = @{
    LogName      = "System"
    ProviderName = "Microsoft-Windows-Kernel-Power"
    Id           = 105, 506, 507
    StartTime    = $sinceUtc.ToLocalTime()
    EndTime      = $untilUtc.ToLocalTime()
}
$events = @()
try {
    $raw = Get-WinEvent -FilterHashtable $filter
} catch [System.Exception] {
    # Get-WinEvent throws when nothing matches.
    if ($_.FullyQualifiedErrorId -like "NoMatchingEventsFound*") { $raw = @() } else { throw }
}
foreach ($e in ($raw | Sort-Object TimeCreated)) {
    $item = [ordered]@{
        utc = $e.TimeCreated.ToUniversalTime().ToString("yyyy-MM-ddTHH:mm:ss.fffZ")
        id  = $e.Id
    }
    if ($e.Id -eq 105) {
        $xml = [xml]$e.ToXml()
        foreach ($d in $xml.Event.EventData.Data) {
            if ($d.Name -eq "AcOnline") { $item["ac_online"] = ($d.'#text' -eq "true") }
        }
    }
    $events += [pscustomobject]$item
}
$repo = Split-Path -Parent (Split-Path -Parent $PSScriptRoot)
$outDir = Join-Path $repo "benchmark\results\host"
New-Item -ItemType Directory -Force -Path $outDir | Out-Null
$name = "power-events-{0}-{1}.json" -f $sinceUtc.ToString("yyyyMMddTHHmmssZ"), $untilUtc.ToString("yyyyMMddTHHmmssZ")
$doc = [ordered]@{
    source    = "Windows System log, Microsoft-Windows-Kernel-Power: 105 power source change (AcOnline), 506 entering Modern Standby, 507 exiting Modern Standby"
    host      = "the Windows host of the WSL2 lab"
    since     = $sinceUtc.ToString("yyyy-MM-ddTHH:mm:ssZ")
    until     = $untilUtc.ToString("yyyy-MM-ddTHH:mm:ssZ")
    generated = [datetime]::UtcNow.ToString("yyyy-MM-ddTHH:mm:ssZ")
    events    = $events
}
$json = $doc | ConvertTo-Json -Depth 4
[IO.File]::WriteAllText((Join-Path $outDir $name), $json + "`n", (New-Object Text.UTF8Encoding($false)))
Write-Output ("{0}: {1} events" -f (Join-Path $outDir $name), $events.Count)
