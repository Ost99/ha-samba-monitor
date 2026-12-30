# Debian service installation

On a Debian 13 Samba server, run `dpkg --print-architecture`. Download the
matching amd64 or arm64 package and `checksums.txt` from the same
[GitHub release](https://github.com/Ost99/ha-samba-monitor/releases).
Use a new directory containing just those two files.

```sh
sha256sum --check --ignore-missing checksums.txt
sudo apt install ./samba-monitor_*_"$(dpkg --print-architecture)".deb
man samba-monitor
```

Proceed only if the downloaded package is listed as OK. The checksum detects a
damaged download. To confirm that this repository's release workflow built a
package newer than v0.1.1, use [GitHub CLI](https://cli.github.com) 2.51 or
newer on any machine before installing. Debian 13 packages an older version
without this command.

```sh
gh attestation verify samba-monitor_*.deb --repo Ost99/ha-samba-monitor \
  --signer-workflow Ost99/ha-samba-monitor/.github/workflows/release.yml
```

The package depends on Samba, CA certificates and Debian init helpers. Its
scripts leave Samba configuration and services alone. First installation leaves
the monitor stopped and disabled until you configure it.

## Configure the publisher

Edit `/etc/samba-monitor/config.toml` with `sudoedit`. The installed
[settings file](../deploy/config.example.toml) includes all supported keys.

- Set `server.id` to your existing stable MQTT server ID or keep the hostname
  if it contains only letters, digits, underscores and hyphens.
- Set `samba.backup_shares` to the dedicated SMB share names, for example
  `["archive"]`. The default recent windows are 30 minutes for backup activity
  and five minutes for general activity.
- Set `mqtt.broker`, for example `ssl://broker.example.net:8883`.
  Plain `tcp://` sends passwords and telemetry unencrypted.
  The monitor logs a warning if it sends a password this way to another host,
  or if the password file is accessible to other users.
- For authentication, set `mqtt.username` and `mqtt.password_file`. Use an
  absolute path such as `/etc/samba-monitor/mqtt-password`. Reuse an existing
  root-only password file or create one with the following commands. Enter
  just the password on one line in the editor.

```sh
sudo touch /etc/samba-monitor/mqtt-password
sudo chown root:root /etc/samba-monitor/mqtt-password
sudo chmod 600 /etc/samba-monitor/mqtt-password
sudoedit /etc/samba-monitor/mqtt-password
```

Stop any manually running publisher using the same MQTT client ID before
starting the service. Check the settings offline, then start it and inspect
the journal.

```sh
sudo samba-monitor --check-config && sudo systemctl enable --now samba-monitor.service
sudo systemctl status samba-monitor.service
sudo journalctl -u samba-monitor.service -n 30
```

Confirm [MQTT discovery](mqtt.md) and collector health in Home Assistant.
The offline check reads credentials but cannot verify broker access or Samba.
Samba 4.22 requires root for smbstatus. The unit drops Linux capabilities and
sees a read-only filesystem, except for /run/samba, a private /tmp and the
Samba registry. It hides home directories, /srv, /mnt, /media, password
databases and other services' sockets in /run. Keep secrets and custom CA files
under /etc/samba-monitor.

The service may use 1 GB of memory. smbstatus can exceed that with several
thousand open handles. It is then stopped, health shows `samba_error` and
collection resumes when the count drops. To raise the limit, or if Samba uses a
custom `lock directory`, run `sudo systemctl edit samba-monitor` and add the
relevant lines.

```ini
[Service]
MemoryMax=2G
BindPaths=/run/custom-samba
```

## Updates and removal

Install newer packages with the same apt command. Debian tracks the TOML
file as a conffile and may prompt if both you and the package changed it.
Upgrades restart an active monitor, clearing in-memory history. After manual
edits run `sudo samba-monitor --check-config && sudo systemctl restart samba-monitor`.

Use `sudo apt remove samba-monitor` to stop and remove the monitor while
keeping settings. Use `sudo apt purge samba-monitor` to remove the packaged
configuration too. Operator-created password and CA files remain.
