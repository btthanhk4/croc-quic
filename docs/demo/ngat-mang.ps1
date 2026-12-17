# Demo croc-quic: cut the streamer's network for a few seconds, on one laptop.
# Usage, in the streamer's window, after demo-env.ps1 or relay-lan.ps1:
#   . .\ngat-mang.ps1
# It opens a window that passes UDP datagrams between this window and the relay.
# Start "croc-quic.exe live" here, and press Enter in that window to drop every
# datagram for 5 seconds. The viewers use other windows and are not affected.
# The relay's certificate is still checked: this program only moves datagrams.
param([int]$Seconds = 5, [int]$Port = 9109, [string]$Serve)

if ($Serve) {
    Add-Type -TypeDefinition @'
using System; using System.Collections.Generic; using System.Net; using System.Net.Sockets; using System.Threading;
public static class UdpCut {
    public static volatile bool Open = true;
    static Socket front;
    static Socket Udp(IPAddress ip, int port) {
        var s = new Socket(AddressFamily.InterNetwork, SocketType.Dgram, ProtocolType.Udp);
        s.ReceiveBufferSize = 4 << 20; s.SendBufferSize = 4 << 20;
        s.IOControl(-1744830452, new byte[4], null); // a closed peer is not an error
        s.Bind(new IPEndPoint(ip, port)); return s;
    }
    public static void Start(int port, string host, int relayPort) {
        IPAddress ip = null;
        foreach (var a in Dns.GetHostAddresses(host)) if (a.AddressFamily == AddressFamily.InterNetwork) { ip = a; break; }
        var relay = new IPEndPoint(ip, relayPort); front = Udp(IPAddress.Loopback, port);
        var t = new Thread(() => {
            var buf = new byte[65536]; var backs = new Dictionary<string, Socket>();
            while (true) {
                EndPoint from = new IPEndPoint(IPAddress.Any, 0); int n;
                try { n = front.ReceiveFrom(buf, ref from); } catch (SocketException) { continue; }
                Socket back; string key = from.ToString();
                if (!backs.TryGetValue(key, out back)) {
                    back = Udp(IPAddress.Any, 0); backs[key] = back; var b = back; var client = from;
                    var r = new Thread(() => Back(b, client)); r.IsBackground = true; r.Start();
                }
                if (Open) try { back.SendTo(buf, n, SocketFlags.None, relay); } catch (SocketException) { }
            }
        });
        t.IsBackground = true; t.Start();
    }
    static void Back(Socket back, EndPoint client) {
        var buf = new byte[65536];
        while (true) {
            EndPoint from = new IPEndPoint(IPAddress.Any, 0); int n;
            try { n = back.ReceiveFrom(buf, ref from); } catch (SocketException) { continue; }
            if (Open) try { front.SendTo(buf, n, SocketFlags.None, client); } catch (SocketException) { }
        }
    }
}
'@
    $i = $Serve.LastIndexOf(":")
    [UdpCut]::Start($Port, $Serve.Substring(0, $i), [int]$Serve.Substring($i + 1))
    Write-Host "127.0.0.1:$Port <-> the relay, UDP. Close this window to stop."
    while ($true) {
        Write-Host "Press Enter to cut the network for $Seconds s" -ForegroundColor Cyan
        if ($null -eq [Console]::In.ReadLine()) { Start-Sleep -Seconds 86400 }
        [UdpCut]::Open = $false; Write-Host "$(Get-Date -Format HH:mm:ss)  CUT" -ForegroundColor Red
        Start-Sleep -Seconds $Seconds
        [UdpCut]::Open = $true; Write-Host "$(Get-Date -Format HH:mm:ss)  back" -ForegroundColor Green
    }
}

if (-not $env:CROC_RELAY) {
    Write-Host "Set the relay first: . .\demo-env.ps1 (Sydney) or . .\relay-lan.ps1 (LAN)." -ForegroundColor Red
    return
}
if ($env:CROC_RELAY -eq "127.0.0.1:$Port") { Write-Host "This window goes through it already."; return }
Start-Process powershell -ArgumentList "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", "`"$PSCommandPath`"",
    "-Serve", $env:CROC_RELAY, "-Port", $Port, "-Seconds", $Seconds
$env:CROC_RELAY = "127.0.0.1:$Port"
Write-Host "This window now reaches the relay through 127.0.0.1:$Port. Start the broadcast here:" -ForegroundColor Green
Write-Host "  .\croc-quic.exe live --simulcast"
Write-Host "Then press Enter in the other window to cut the network for $Seconds s."
