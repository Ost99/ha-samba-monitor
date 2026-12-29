# Architecture

The Go agent runs locally on each Samba host. Collection stays independent of
MQTT and Home Assistant so a single observation can be inspected offline.
The optional dashboard will consume published data without access to Samba.
The agent has no command channel or maintenance actions.

## Samba observations

The agent invokes `/usr/bin/smbstatus --json` directly with a four-second
timeout and a provisional 16 MiB stdout limit. A failed command or incomplete
response yields an error. All three collection objects must be present, even
when empty. Required timestamps accept both compact and colon-separated UTC
offsets. Unused expiration dates are ignored.

Each open handle keeps its own access mask. Read, write and append flags
determine its mode. Missing flags yield unknown access. Share modes describe
sharing permissions and do not establish access.

A handle's `candidate_sessions` match its UID and all four server ID fields.
Its `candidate_tcons` come from those sessions via session ID. Null means no
match and multiple IDs preserve ambiguity. Samba 4.22.11 supplies no service
path on tree connections, so even a single candidate is an inference. Keep
the file's service path separately. Channel addresses remain as reported by
Samba until traffic correlation is implemented.

Synthetic fixtures follow the upstream [Samba JSON writer](https://github.com/samba-team/samba/blob/samba-4.22.11/source3/utils/status_json.c).

## TCP observations

On Linux, request established TCP sockets via NETLINK_SOCK_DIAG with
INET_DIAG_INFO. Filter by local port in the kernel and verify the response.
Both address families share a three-second deadline. A truncated, interrupted
or failed dump invalidates the sample.

We evaluated vishvananda/netlink's SocketDiagTCPInfo and mdlayher/netlink.
The former requests all TCP states and hides the original TCP_INFO length
behind a decoded structure. The latter handles netlink transport but still
requires the diagnostic schema. Using Go's syscall netlink parser keeps the
port filter, deadline and counter availability explicit without dependencies.
The trade-off is maintaining Linux UAPI offsets. Loopback tests check them
against actual transfers.

Match successive observations by both endpoints and the kernel socket cookie.
Divide received and acknowledged byte differences by monotonic elapsed time.
Raw sent and retransmitted bytes are cumulative. Unacknowledged segments
are a point-in-time count. Missing fields are null. Rates are measured sums
only. New sockets, unavailable identities or counters, resets and invalid
intervals increment unmeasured_sockets. Closed sockets drop out, so transfers
entirely between polls and final bytes before close can be missed.

Match each unique socket to Samba channels by both addresses and ports.
Multiple channels can contribute to one session. A shared socket contributes
once to the server total and the shared subtotal, and never to individual
sessions or users. Unmatched traffic is separate. Session and username totals
include only uniquely matched sockets. Samba and TCP samples are asynchronous,
so attribution is approximate during session changes. No per-share or file
payload rate is inferred.

## Monitoring engine

Each process tracks one server. Watch mode polls immediately, then runs
one synchronous cycle per interval. An overrun skips missed work and waits
one interval before retrying. A TCP failure discards the rate baseline.
A successful Samba observation drops sessions no longer present. A reused
session ID with a different creation time starts with fresh history.

The monitor evaluates activity in this order.

1. A failed Samba collection makes the server state unknown. Session data
   is unavailable. Ignore connection flags and handle counts for that poll.
2. Combined measured throughput at or above the threshold means transferring.
3. Any definite handle means files_open, including read-only handles when
   there is no traffic. Count each handle once at server level. A handle with
   several candidate sessions increments possible_handles for each candidate.
4. Incomplete measurements or ambiguous handles prevent an idle conclusion.
   Missing and shared channels leave individual rates incomplete. Server
   totals still include shared traffic once.
5. A server without sessions is disconnected. Connected sessions are
   recently_active while either activity window applies. Ordinary handles and
   significant TCP traffic use the general window (5 minutes). Confirmed backup
   handles use the backup window (30 minutes). Each timer runs from its last
   observation. Ambiguous handles never extend the backup window. Otherwise
   the session is idle.

last_traffic records even small positive rates. recent_traffic uses significant
traffic only. last_open_handle records when the handle was last seen.
handle_seconds uses the same file and handle keys as open_files and opens.
Session and handle durations use Samba creation and opening times.

Health timestamps refer to observation cycles. Age is in seconds since
the last success at the time of the current cycle, or null before success.
A complete observation requires both collectors, measured socket deltas and
channel coverage. A successful baseline dump can therefore have a complete
status of failed while the traffic collector itself has succeeded.
