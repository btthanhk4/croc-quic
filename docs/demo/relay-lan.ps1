# Demo croc-quic inside one LAN: the relay runs on this laptop, not in Sydney.
# Usage (in this folder):   . .\relay-lan.ps1
#   . .\relay-lan.ps1 -Ip 192.168.1.20     when the laptop has several networks
# It opens the relay in its own window, points this PowerShell window to it and
# prints one line for the other machines on the same Wi-Fi.
# Close the relay's window to stop it. To go back to Sydney: . .\demo-env.ps1
param([string]$Ip, [int]$Port = 9009)

$exe = Join-Path $PSScriptRoot "croc-quic.exe"
$log = Join-Path $env:TEMP "croc-quic-relay-lan.log"
if (-not $Ip) {
    # The address of the interface that carries the default route.
    $route = Get-NetRoute -DestinationPrefix "0.0.0.0/0" -ErrorAction SilentlyContinue |
        Sort-Object { $_.RouteMetric + $_.InterfaceMetric } | Select-Object -First 1
    if ($route) {
        $Ip = (Get-NetIPAddress -InterfaceIndex $route.InterfaceIndex -AddressFamily IPv4 | Select-Object -First 1).IPAddress
    }
}
if (-not $Ip) {
    Write-Host "No network found. Join the Wi-Fi first, or give -Ip." -ForegroundColor Red
    return
}

# croc's default relay password. Anybody on this LAN could use the relay, but
# not read a file or a broadcast: those keys come from the code phrase.
$env:CROC_PASS = "pass123"
if (Test-Path $log) { Remove-Item $log }
$command = "`$Host.UI.RawUI.WindowTitle = 'croc-quic relay (LAN)'; & '$exe' relay --port $Port | Tee-Object -FilePath '$log'"
Start-Process powershell -ArgumentList "-NoProfile", "-NoExit", "-Command", $command

$fingerprint = $null
for ($i = 0; $i -lt 50 -and -not $fingerprint; $i++) {
    Start-Sleep -Milliseconds 200
    if (Test-Path $log) {
        $m = Select-String -Path $log -Pattern "certificate SHA-256: ([0-9A-Fa-f:]+)" | Select-Object -First 1
        if ($m) { $fingerprint = $m.Matches[0].Groups[1].Value }
    }
}
if (-not $fingerprint) {
    Write-Host "The relay did not start; its window tells why (is UDP port $Port already in use?)." -ForegroundColor Red
    return
}
$env:CROC_RELAY = "${Ip}:$Port"
$env:CROC_RELAY_CERT_SHA256 = $fingerprint

Write-Host "Relay on this laptop: $env:CROC_RELAY (UDP). This window uses it now." -ForegroundColor Green

# Windows blocks a new program until somebody presses "Allow access".
Start-Sleep -Seconds 1
$blocked = Get-NetFirewallApplicationFilter -Program $exe -ErrorAction SilentlyContinue |
    Get-NetFirewallRule -ErrorAction SilentlyContinue | Where-Object { "$($_.Action)" -eq "Block" }
if ($blocked) {
    Write-Host "The Windows firewall still blocks this program, so other machines cannot reach the relay." -ForegroundColor Yellow
    Write-Host "Press 'Allow access' in the firewall window. No such window? Run this in PowerShell as administrator:" -ForegroundColor Yellow
    Write-Host "Get-NetFirewallApplicationFilter -Program '$exe' | Get-NetFirewallRule | Set-NetFirewallRule -Action Allow"
}
Write-Host ""
Write-Host "Paste this line into PowerShell on every other machine:"
Write-Host "`$env:CROC_RELAY='$env:CROC_RELAY'; `$env:CROC_PASS='pass123'; `$env:CROC_RELAY_CERT_SHA256='$fingerprint'" -ForegroundColor Cyan
Write-Host ""
Write-Host "The certificate is new every time the relay starts, so the line changes too."
