# Midos Tunnel · User manual

[فارسی](guide-fa.md) · [Releases](https://github.com/jenaze/midos-tunnel/releases) · [Actions](https://github.com/jenaze/midos-tunnel/actions/workflows/release.yml)

1. [Your first two-server tunnel](#start)
2. [Port and firewall planner](#planner)
3. [Installation, login and upgrades](#install)
4. [Reverse and manual setup](#reverse)
5. [Tunnels and connection details](#tunnels)
6. [Transport reference](#transport)
7. [Advanced settings](#advanced)
8. [Servers and the mother server](#servers)
9. [Network designer](#designer)
10. [Multi-IP bonding](#bond)
11. [Multi-location](#multi)
12. [Kernel tunnels](#kernel)
13. [Route test and speed reports](#benchmark)
14. [Dashboard and traffic](#dashboard)
15. [Settings, certificates and backup](#settings)
16. [Health, audit and troubleshooting](#health)

> Screenshots show the Midos panel with demo data. Orange outlines mark the relevant controls. Use your own addresses and keys.

<a id="start"></a>

## Your first two-server tunnel

> Panel on a separate machine? Select New tunnel → Between registered servers, choose Direct or Reverse and continue. Select the Iran and destination servers. Review port mappings before Confirm and create. See Multi-location for details. The example below covers local installation. Some screenshots show the previous interface.

![Side navigation](walkthrough/en/workspace.jpg)

**Side navigation** · On small screens open the menu from the top bar.

You have a web service abroad and want users to reach it through the Iran server. Start in the panel installed on the Iran server. You can use this method without enrolling either machine in Servers.

> Confirm and create sets up this end only. Next, open the tunnel, click Set up the other side and run the generated command on the server abroad.

### 1. Before you start

Replace `192.0.2.10` with your Iran server’s address and `198.51.100.20` with the server abroad. You need administrative access to both. See Installation if the panel is missing.

On the server abroad, check the web service. Fix the service or port first if it does not respond. This example uses a test HTTP service.

```bash
curl -i --max-time 5 http://127.0.0.1:8080/
```

If port 8080 is free and you need a test service, run these lines in a separate terminal abroad. Leave it open and press Ctrl+C when finished.

```bash
demo=$(mktemp -d) && cd "$demo" && printf 'midos-ok\n' > index.html && python3 -m http.server 8080 --bind 127.0.0.1
```

### 2. Fill in the form in Iran

1. Choose New tunnel → On the panel host → Direct → Continue. Enter `ir-web` and choose Iran (users) as the panel host role.

   ![Start here](walkthrough/en/new.jpg)

   **Start here** · In Iran open Tunnels and select New tunnel. This is the empty state.

2. Select Direct. Enter `18080:8080` in TCP ports. Leave UDP empty. Keep the balanced preset and the generated key.

3. Under Transport › Connection routes choose TLS and enter `198.51.100.20:24443` with the real address abroad. Keep just this route and leave bonding off for the first test.

   ![Iran · direct dialer](walkthrough/en/direct.jpg)

   **Iran · direct dialer** · Enter the remote address and carrier port in the highlighted row. In Basics, entry 18080 maps to service 8080. Keep your own generated key.

4. Check `client`, endpoint and port mapping in the preview. Click Review, then Confirm and create. An empty live carrier list is expected until the peer is installed.

   ![At the foot of the form · create the first end](walkthrough/en/submit.jpg)

   **At the foot of the form · create the first end** · Check the destination, then click the highlighted button. Direct mode still needs a listener abroad.

### 3. Install the peer abroad

1. Open `ir-web` in Tunnels. Click Set up the other side. Expand the peer configuration and verify `server`, listener `24443` and local service port `8080`.

   ![Find the peer installer in Details](walkthrough/en/connected.jpg)

   **Find the peer installer in Details** · Use the highlighted action at the top. The illustrated carriers show the connected state. The list may initially be empty.

2. Run the copied command only in a root terminal on the server abroad. It installs the binary, configuration and service. Back up any existing tunnel with the same name before replacing it.

   ![Abroad · private setup command](walkthrough/en/peer.jpg)

   **Abroad · private setup command** · Scroll to the peer card. Copy your own command using the button next to it and run it only in the SSH terminal abroad. This screenshot deliberately has no runnable command.

> The setup link lasts up to two hours and grants access to secret configuration. The generated command uses `curl -k` and skips certificate verification. Check the URL and review the script before running it. With a trusted certificate use verified retrieval without `-k` or configure manually. Never include the link in tickets.

### 4. Test end to end

Refresh tunnel details in Iran. Look for at least one live carrier. From an allowed device that can reach the entry port run this with the real Iran address.

```bash
curl -i --max-time 10 http://192.0.2.10:18080/
```

For the sample service expect `midos-ok` and increasing port counters. For non-HTTP services use the actual application client. Close the temporary entry after testing.

<a id="planner"></a>

## Port and firewall planner

### Three ports, three jobs

User entry `18080/TCP` is in Iran. Allow authorized users in both host and provider firewalls. This is the port users connect to.

Carrier `24443/TCP` connects the servers over TLS. Direct requires inbound abroad from Iran. Reverse requires inbound in Iran from abroad. The dialing end also needs outbound access.

The service is `127.0.0.1:8080` abroad. No public 8080 rule is needed when hosted there. The panel’s HTTPS management port is separate. The second server needs access to the panel address for peer setup.

### Mappings and ranges

`443` keeps the same port at both ends. `18080:8080` maps entry to service. `8000-8010` is inclusive. Combine entries as `18080:8080,8443,9000-9003`.

`18080=10.0.0.5:8080` forwards via the server abroad to an authorized private service. Check reachability from that server first. An example UDP entry is `51820`. Service traffic and carrier transport are separate choices.

> Avoid overlaps with panel, SSH, services or listeners on the same address and protocol. Check each host for occupied sockets.

```bash
ss -lntup
```

<a id="install"></a>

## Installation, login and upgrades

Use Linux with systemd, root access and amd64 or arm64. For the first example install the panel in Iran. One mother server suffices for central management. Save the full URL including port and private path, username and password.

### Published release or recent build

Download published files from Releases. If a feature such as path visualization is missing, use Actions › Midos release and download `midos-linux` from a successful run for the desired code. A draft does not automatically become the latest public release.

Put the ZIP in a fresh directory on the host. Run as root. `setup.sh` checks the files. System dependencies may still require internet.

```bash
unzip midos-linux.zip -d midos-linux && cd midos-linux && bash ./setup.sh
```

For the latest public release download the script, inspect it and then run it on the target server.

```bash
curl -fsSL https://github.com/jenaze/midos-tunnel/releases/latest/download/install.sh -o install.sh
```

```bash
less install.sh
```

```bash
bash ./install.sh
```

`MIDOS_PANEL_PORT=2053` selects the first panel port. `MIDOS_NO_KERNEL=1` skips kernel setup. `MIDOS_RESET_PASSWORD=1` resets credentials. Online installers accept a published tag in `MIDOS_VERSION` and a download source in `MIDOS_MIRROR`.

### Login and recovery

Open the printed URL and enter the username, password and captcha. Switch language using FA or EN. The first two commands show the address and service status. Use the last only to reset the password.

```bash
midos-tunnel panel url
```

```bash
systemctl status midos-tunnel-panel
```

```bash
midos-tunnel panel passwd
```

<a id="reverse"></a>

## Reverse and manual setup

### When the server abroad must dial

1. In Iran choose New tunnel → On the panel host → Reverse → Continue. Choose `ir-rev`, Iran and Reverse. If the first example is running, choose a new entry such as `18081:8080`.

2. In Listening ports on this server enable TLS / WebSocket on `24444`. Allow that port in Iran from the server abroad. Keep unused listeners off.

   ![Iran · reverse listener](walkthrough/en/reverse.jpg)

   **Iran · reverse listener** · Enable the TLS listener and enter 24444. Users connect on 18081.

3. Create it and complete Set up the other side abroad. The server abroad should dial `192.0.2.10:24444`. Users still connect to Iran on 18081.

   ![Abroad · reverse dialer](walkthrough/en/reverse-dial.jpg)

   **Abroad · reverse dialer** · For manual setup choose Abroad and Reverse. Dial the Iran address on 24444. The local service stays on 8080.

### If both servers already have panels

Instead of running the generated command, create a tunnel abroad with Abroad (services), the same type and PSK, target `127.0.0.1` and service port `8080`. Direct needs a TLS listener abroad. Reverse needs a TLS route to Iran. Match Mux, transport settings and bonding at both ends.

![For comparison · direct listener abroad](walkthrough/en/listener.jpg)

**For comparison · direct listener abroad** · For manual Direct use this form instead of the previous one. Enter just 8080 under service ports abroad and enable TLS on 24443.

> Iran is the user side and abroad is the service side. Reverse only changes who initiates the carrier. Use one setup method per end.

### Verify the reverse route

With the chapter one demo service running abroad, replace the Iran IP and run this on a client. Expect `midos-ok`. If the carrier is down, check outbound TCP from abroad to Iran on port 24444.

```bash
curl -fsS --max-time 10 http://192.0.2.10:18081/
```

<a id="tunnels"></a>

## Tunnels and connection details

### List and actions

Tunnels contains local entries, creation and managed links between other servers. Edit a managed cable to update both ends. Local tunnel details change only the current machine.

Start and Stop control the service. Restart interrupts sessions. Finish Edit with Save and restart. Coordinate changes to PSK, Mux, direction, path or carrier port with the peer. Back up before deleting and check the other end for a remaining service.

### Restart both ends

In Tunnels use Restart both ends beside Edit, or select an applied cable in Network Design. Verify the two hosts and select the intended cable for a shared kernel hub. For standalone tunnels Restart locally only affects the panel host.

> Confirmation interrupts existing connections. A kernel hub restart affects every peer on that hub. Settings, ports and keys are preserved. The standby service restarts only if you select the separate checkbox.

Read each result separately. If one fails, check management access and service status on that host. An active unit alone does not confirm end-to-end connectivity. After reconnection, test the Iran entry with the destination application.

### Details and diagnosis

Inspect role, service name, prioritized endpoints or listeners, ports, version and last error. Add a backup route for failure of the main endpoint. This alone does not combine bandwidth.

Enable live statistics. For each carrier inspect path number, peer, uptime, RTT, variation and retransmissions where available. A dash means no measurement. Compare port counters before and after a request.

![A connected tunnel in Details](walkthrough/en/connected.jpg)

**A connected tunnel in Details** · Read uptime and RTT for each carrier. Watch port counters change when sending a real request via Iran.

Run the connection test on the dialing end. Success alone does not verify the application behind the tunnel. Choose the log line count and load logs. Redact secrets and setup links before sharing.

<a id="transport"></a>

## Transport reference

### TCP carriers

These are listener defaults. Use the same alternative port at both ends. Route test uses separate test ports.

TLS · `443/TCP` is a starting point. See SNI and fingerprint in Advanced. If a web server occupies 443 choose a free port such as 24443.

WebSocket · `443/TCP` shares the TLS listener. Set a matching path such as `/relay`. With a web proxy check the Host header and WebSocket upgrade support.

Plain TCP · `8080/TCP` has no TLS wrapper. Sensitive services need application encryption. Avoid conflicts with the service on the same host.

Stealth · `8443/TCP` is an encrypted TCP carrier. Shaping changes frame sizes and adds traffic.

gRPC · `2096/TCP` needs TLS and HTTP/2. Match service names. The default name is `GunService` and an example path is `/GunService/Tun`.

SSH · Login usually uses `22`. Supply an authorized username and password or private key. The internal relay defaults to `127.0.0.1:8710`. Keep it private. Verify that forwarding is permitted for the account.

### Other carriers

KCP + FEC · `4000/UDP` is worth measuring on lossy links. Match data and parity shards. More parity costs bandwidth.

QUIC · `8443/UDP` requires working UDP in both directions. TCP on the same number is insufficient.

DNS · `53/UDP` is a direct KCP-based carrier. Check for an existing DNS service. The endpoint is not a public resolver.

ICMP · Use an address without a port and raw socket privileges. Ordinary ping behavior can change. One carrier only, with no bonding.

<a id="advanced"></a>

## Advanced settings

### Performance and compatibility

Use Balanced for a baseline. Turbo allocates more resources. Try Aggressive and Throughput while monitoring memory, CPU and latency under load. Change one variable at a time. The balanced preset is separate from bonding mode.

Parallel carriers range from 1 to 16. Compare 2 and 4 with the same route and data size. Mux v1 is the default. V2 uses separate flow windows. Match versions at both ends. Bonding sets the count and v2 automatically.

Generate a separate PSK per tunnel. New key replaces the current value. Treat JSON previews, backups and peer configs as secrets.

Enable PROXY v2 only for a destination that expects this header. Otherwise the application sees unexpected initial bytes. If traffic breaks, align both tunnel ends and the service.

### Protocol-specific fields

SNI sets the TLS handshake name and Fingerprint selects the ClientHello profile. For WebSocket, Host routes web requests and HTTP Listen enables a server-side HTTP listener. Enable only if required. HTTP between proxy and origin is unencrypted.

![Advanced fields and WebSocket](walkthrough/en/advanced.jpg)

**Advanced fields and WebSocket** · For WebSocket use the same path on both ends. Leave this field empty for the basic TLS example.

Decoy handles unknown listener connections. Camouflage applies to TLS. Padding adds overhead on TLS and WS. TLS Fragment affects the dialer and Shape affects Stealth. These options do not guarantee security or speed.

Rotation is off at 0 and starts at 30 seconds. Maximum security changes several fields at once. Recheck endpoint, port, SNI, carrier count and the preview afterwards.

<a id="servers"></a>

## Servers and the mother server

1. On the mother panel open Servers › Add server. Set `ir-1`, type Iran, address, SSH user and port. Start installation with an authorized password or private key. Choose roles according to where the service runs.

   ![Mother panel · register the hosts](walkthrough/en/servers.jpg)

   **Mother panel · register the hosts** · Choose Add server. The multi-location example uses one ready Iran hub and two ready servers abroad.

2. Choose Abroad for `de-1`. If the mother is one endpoint, do not add it again. Change its role in Network designer to Iran or Abroad. Manager only controls other nodes.

   ![Enroll another server abroad](walkthrough/en/enroll.jpg)

   **Enroll another server abroad** · Check the Abroad role, management address and SSH port. Authenticate separately for each machine. Credentials are intentionally blank.

3. Watch installation steps and output until ready. For login errors check SSH address, port and privileges. Managed installation establishes ongoing key-based access. Restrict access to the mother.

### Server card

Read CPU, RAM, receive, transmit, uptime and attached tunnels. Benchmark or bench.sh measures host resources, disk and transfers to multiple locations over several minutes. Use Route test to measure this specific pair.

For migration choose Change IP, check the new address, SSH port and affected links. Rebuild may interrupt connections. Review bonding pairs too. Reinstall refreshes host software. Review cables before removing a host.

<a id="designer"></a>

## Network designer

### Build both ends with one cable

1. Drag hosts from the palette or click a device type. Position affects the map only. Provision draft nodes using the add and install action.

2. Choose Direct tunnel. Click Iran and then Abroad. Select the cable. Set TLS, carrier port `24443`, TCP `18080:8080`, empty UDP and Balanced.

   ![Cable tool and two endpoints](walkthrough/en/palette.jpg)

   **Cable tool and two endpoints** · Select Direct, click IR-1, then DE-1. NL-1 is not connected in this example.

3. If the manual example is running, choose unused ports instead. Click Apply this cable and inspect both installation results. Saving retains the layout. Applying provisions the connection.

   ![Apply to both hosts](walkthrough/en/apply.jpg)

   **Apply to both hosts** · Verify the entry mapping and carrier port before applying. This managed method does not require the manual peer command.

4. For multiple cables resolve entry and carrier conflicts first, then Apply all cables. For an active cable use Edit this tunnel to change it or Reapply to rebuild existing settings.

### Restart both ends

Select the cable and choose Restart both ends beside Edit. Reapply rebuilds the configuration. See Tunnels for interruption and standby details.

### Automatic fallback

Requires a fallback-capable build from main. Upgrade the manager and all participating servers to compatible versions before applying. The screenshots above predate this feature.

1. Enroll Iran, Germany and optionally the Netherlands. Run the same service on port `8080` at both destinations. In Network Design create a Direct Iran–Germany cable using TLS on `24443` and entry `18080:8080`. Use Edit for an active cable.

2. Enable Automatic fallback. For a protocol outage, choose Same server abroad and QUIC on `24444`. For host failure select the Netherlands as standby. You may also change protocol at the same time. Each cable has one standby.

3. Direct listens on the standby destination. Reverse listens in Iran. Allow QUIC over UDP from the peer in the provider firewall. Apply the cable and verify Standby ready. New tunnel → Between registered servers also offers this control per destination row.

In a test environment stop only the primary carrier. Make a fresh request through the same Iran entry. Using standby means the primary carriers are down and the backup is connected. Once the primary returns, new streams prefer it again.

> Fallback detects carrier loss. It does not cover application failure behind a healthy carrier, an Iran hub outage or migration of broken streams. A warm standby uses resources and keepalive traffic. Kernel tunnels are excluded.

### Map controls

Select moves nodes or opens details. Rotate, zoom, fit and auto layout change the view. Esc cancels cable creation. Removing an applied cable affects the real service.

Test protocols on a draft opens the pair in Route test. Test cable paths on an active software link selects that link for comparison. Start the test explicitly.

<a id="bond"></a>

## Multi-IP bonding

1. Select Multi-IP bonding in the designer palette and click the two devices. Alternatively open bonding in a software tunnel form. For reverse, change cable direction before applying.

2. Choose one endpoint for protocol and port. Provide 2–8 unique IPv4 pairs in identical order at both ends. The table supplies the addresses. Assign each source IP to the dialer and listen on all destination addresses.

3. For two Iran IPs enter `192.0.2.10 → 198.51.100.20` and `192.0.2.11 → 198.51.100.20`. For two IPs abroad repeat Iran and change the second abroad address to `198.51.100.21`. Copy buttons fill only empty cells.

4. For two addresses at each end enter two different pairs and Generate all pairs. Expect four paths. Columns remain Iran and Abroad. Reverse dials from abroad.

   ![Two IPs per side and four pairs](walkthrough/en/bond.jpg)

   **Two IPs per side and four pairs** · Check the order after generating pairs. For two IPs only in Iran, use two rows sharing the same abroad IP.

### Mode and status

Balance assigns new TCP connections using active stream count, smoothed RTT, RTT variation and recent retransmission or loss counters when available. Start here for multiple users. Experimental Stripe splits one connection. A slow or lost path can slow or break the entire stream. Bonding does not cover ICMP, kernel tunnels or splitting a UDP flow.

Enable Separate paths on map. Select a row to highlight its line. Green indicates both ends reported, amber one end, red missing path and gray unavailable telemetry. Carrier RTT differs from application latency. Multiple addresses can share the same capacity.

![Identify individual paths on the map](walkthrough/en/paths.jpg)

**Identify individual paths on the map** · Select a path row and match the highlighted line to its address pair. Latency values are illustrative.

<a id="multi"></a>

## Multi-location

1. Choose New tunnel → Between registered servers, choose the connection type and continue. Select a ready Iran hub, including the mother if it has this role. Review ports already in use.

   ![1 · Connection](walkthrough/en/method.jpg)

   **1 · Connection** · Keep Between registered servers for a separate manager. Switching connection types leaves this screen in place until you continue.

2. Choose transport, preset, carrier count and Mux. Select or add a ready server abroad for each location and enter its TCP or UDP ports.

   ![2 · Configure](walkthrough/en/configure.jpg)

   **2 · Configure** · Find preset, carriers and Mux under Advanced connection settings. Select a standby server in the same destination row for fallback.

3. For example set `18080:8080` for Germany and `18081:8080` for the Netherlands. In reverse use different Iran carrier ports, e.g. 24443 and 24444. Verify the port map shows two distinct entries.

   ![One Iran host and two independent destinations](walkthrough/en/multi.jpg)

   **One Iran host and two independent destinations** · Enter 18080:8080 for DE-1 and 18081:8080 for NL-1. Both destinations need their own service on 8080.

4. This is a separate example. If the preceding examples still use these ports, choose two free entries and adjust the tests below. Check each destination IP in the preview. 

   ![Final port map check](walkthrough/en/multi-map.jpg)

   **Final port map check** · Check both rows before deployment. For HTTP services, test both ports on the same Iran IP after deployment.

5. Choose Review → Confirm and create and inspect each row. Test both entries separately. This maps services to different hosts. For multiple IPs on the same pair use bonding.

   ![3 · Review](walkthrough/en/confirm.jpg)

   **3 · Review** · Verify host addresses and ports before confirming. Back retains the draft in this window.

### How can I verify that the destinations are correct?

Limit inbound access to the test device. If 8080 is free on both destinations, run these temporary Python 3 servers in separate SSH sessions. Keep both terminals open until the test ends.

On the German host `DE-1`

```bash
demo=$(mktemp -d) && cd "$demo" && printf 'DE-1\n' > index.html && python3 -m http.server 8080 --bind 127.0.0.1
```

On the Dutch host `NL-1`

```bash
demo=$(mktemp -d) && cd "$demo" && printf 'NL-1\n' > index.html && python3 -m http.server 8080 --bind 127.0.0.1
```

On the test device replace the example address with the Iran IP.

```bash
curl -fsS --max-time 10 http://192.0.2.10:18080/
curl -fsS --max-time 10 http://192.0.2.10:18081/
```

Expect `DE-1` then `NL-1`. If reversed, check the destination for each entry in the port map. If only one fails, try `curl http://127.0.0.1:8080/` on that destination and check its carrier. Stop both test services with Ctrl+C and close temporary entries.

<a id="kernel"></a>

## Kernel tunnels

> Check recovery console access, SSH routing and firewall rules first. The kernel form can treat empty ports as all ports. List allowed ports explicitly.

1. Choose New tunnel → On the panel host → Kernel → Continue and set the local role. Enter the local public IP, mode and ports. Start with one test service on an unused port such as 18080. Verify kernel module support and IPv4 forwarding.

2. ESP is the encrypted default. ESP-in-UDP carries it over UDP. MOI (GRE identifier) and FOU differ from IPsec. Check IPsec support at both ends. Keep the kernel mode consistent for a hub.

3. Start with the form’s suggested MTU of 1360. Match the shared passphrase when required. Give each peer a public IP, label and unique slot. For an Iran hub with peer `de` in slot `1`, use slot `1` abroad as well.

4. For two-sided installation verify the management SSH address, user, port and password or key. The watchdog supports recovery. Choose Review → Confirm and create and inspect the output.

   ![Iran · kernel hub with one peer](walkthrough/en/kernel.jpg)

   **Iran · kernel hub with one peer** · Check label de and slot 1 for the peer abroad. The key and login fields are illustrative. This method needs administrative access to the peer.

In Kernel tunnel inspect role, mode, distribution, profile, limits, original IP, services, peers and logs. Ping peers. Restart and rebuild may interrupt multiple peers. Stop preserves the configuration while removal can delete it.

<a id="benchmark"></a>

## Route test and speed reports

### Find the best protocol

1. Choose two ready, updated servers as source and destination. Test only hosts you administer. Start at 8 MiB per direction. Select all, clear selection or restore default ports to adjust the list.

2. Test ports are temporary and firewall rules remain unchanged. Replace busy ports with allowed, free numbers from 1 to 65535. ICMP has no port. Kernel tests require a corresponding active path.

`TCP 45101 · TLS 45102 · WS 45103 · Stealth 45104 · gRPC 45105 · SSH 45106`

`KCP 45107 · QUIC 45108 · DNS 45109 · GRE 45111 · FOU 45112 · ESP 45113 · ESPUDP 45114 · IPsec 45115`

1. Start the sequential tests. Stopping after the current test gives a partial report. Retry failed rows on adjusted ports. Save results using Download CSV report.

   ![Select protocols and volume](walkthrough/en/test.jpg)

   **Select protocols and volume** · Check source and destination and replace occupied test ports. The start button runs protocols in sequence.

Choose one or four parallel streams on a single carrier. The selected volume is divided between them. The protocol score weights median idle RTT over 20 echoes at 20%, loaded P95 RTT at 15% per direction, mean absolute successive RTT difference at 10% and throughput at 20% per direction. The jitter ratio uses a 1 ms offset. Small sample counts in parentheses warrant a larger test. Failed rows are excluded. Compare scores only within the same set. A single success is insufficient to rank alternatives.

### Compare live tunnels

Select a client tunnel with statistics enabled or a managed cable. Sizes 8, 64 and 256 MiB are per direction. Two paths and one combined test at 64 transfer 384 MiB of sample data. Upload goes from client to server and download goes the other way.

Paths run individually. Only Stripe adds a combined stream. This separate live test scores nine idle echoes at 40% and throughput at 30% per direction. This leaves service mode unchanged. For example, 600 Mbps on the best path and 900 combined means 1.5× download. Check again at peak time and with actual concurrent connections.

### TCP reachability

In the lower section select a host or tunnel, test source, ports and TCP, TLS, WS, Stealth, SSH or gRPC. Ports are ranked by failed connects across five attempts, then mean handshake time. A refused connection counts as a failure even on a lossless network. It does not measure download throughput or UDP availability.

<a id="dashboard"></a>

## Dashboard and traffic

Dashboard shows host status, cores, CPU and memory use, receive and transmit charts, health map and local tunnels. When speed is low compare CPU and port counters during a transfer. Host traffic may include other services.

![Check host resources](walkthrough/en/dashboard.jpg)

**Check host resources** · Check CPU load and received and transmitted traffic during a transfer.

In Traffic compare monthly and lifetime totals per row. Use Edit for an eligible local tunnel to set a monthly GB limit. For example 500 sets a 500 GB quota. Zero or empty removes the limit. Fleet rows do not show the limit control.

![Example monthly usage](walkthrough/en/usage.jpg)

**Example monthly usage** · Read monthly and total traffic separately for ir-web. The example cap is 500 GB.

> Hitting the cap can stop the tunnel and send an alert. The next month starts a new counter. Reset changes accounting data. Record the current total first.

<a id="settings"></a>

## Settings, certificates and backup

### Account and notifications

About shows version, user, hostname and public address. To change the password enter the current one and repeat a new password of at least 10 characters. Other sessions are signed out.

For Telegram enter the bot token and chat ID, save and send a test message. A webhook receives events as JSON. Choose a trusted endpoint. Clear and save the URL to disable it. Watchdog restarts failed managed tunnels.

![Account and alert settings](walkthrough/en/settings.jpg)

**Account and alert settings** · Change the password here after installation. Review the backup section before upgrading.

### Panel HTTPS

1. Point a domain such as `panel.example.com` at the panel via an A record. Keep SSH available for recovery. For automatic certificates enter the domain, method and optional email.

2. HTTP-01 requires inbound port 80. TLS-ALPN-01 requires the panel on 443. Resolve conflicts with a carrier first. For manual installation supply PEM certificate and matching private key.

3. After saving and restarting, verify the domain URL with its port and private path. Panel certificates are separate from TLS carriers. Disabling automatic SSL restarts the panel.

### Updates and restore

Download a backup before updating. It contains tunnel keys. Check current and available versions. After installation test both ends and a real service. Rollback restores a previous program version when available.

Restore a `.tar.gz` or `.tgz` archive and check each result. Existing tunnels of the same name are left untouched. Keep a separate host and system configuration backup.

<a id="health"></a>

## Health, audit and troubleshooting

Open Health and run Check again. Review the systemd template, services, restarts, IPv4 forwarding, BBR and disk space. Repair applies a single fix. Quick repair applies multiple fixes. Review effects on other services before changing host-wide settings.

![Review host health](walkthrough/en/doctor.jpg)

**Review host health** · Read each check before selecting a repair.

Refresh Audit. Match event time, address and details with tunnel error timestamps to investigate interruptions. Use service logs for connection-level events.

![Trace events](walkthrough/en/audit.jpg)

**Trace events** · Match event time and address with the service log.

### If the connection fails

No live carriers? Match direction, address, port, TCP or UDP, PSK and Mux. Reverse listens in Iran. Replace the sample systemd unit with the one in Details.

```bash
journalctl -u midos-tunnel@ir-web.service -n 60 --no-pager
```

Carriers up but application unreachable? Test the local service abroad, then the entry in Iran, then the user device. If local access works but remote access fails, inspect the listening address, cloud firewall and allowed source range.

Setup link failing? Check the panel’s public address and port from the peer and generate a fresh link. Port busy? Use `ss -lntup` to identify its owner and choose another tunnel port. Keep unrelated services running.

Only one path active? Check local addresses below. Compare pair order, role and software builds. To assess speed, test once without bonding and again with equal data size at a similar time.

```bash
ip -brief -4 address
```

For complete removal first preview the affected files from the package directory and inspect the list. To remove just one tunnel use its detail page.

```bash
bash ./uninstall.sh --dry-run
```

