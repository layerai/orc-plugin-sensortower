# ORC plugin for Sensor Tower

The [Sensor Tower](https://sensortower.com) feed plugin for [ORC](https://github.com/layerai/orc),
the Open Runtime for Creatives. It feeds a project with market data from your Sensor Tower
account, such as the top ad creatives in a category, the biggest advertisers, store charts and
download or revenue rankings. orc pins each feed's snapshot in `orc.lock`, so every build reads
the same data until you take a new one.

> Status: early. The plugin reads Sensor Tower's API and never writes to it. Its handling of
> responses follows Sensor Tower's published clients; report a response it gets wrong.

## Use it

Requires orc 0.7.0 or later, which can send a credential as a query parameter. An older orc ignores
that and sends the token as a header, which Sensor Tower does not document accepting.

```yaml
# project.yaml
plugins:
  sensortower:
    source: layerai/orc-plugin-sensortower
    version: "~> 0.1"
routes:
  feeds:
    "sensortower://": sensortower
```

```yaml
# feeds.yaml
version: orc/v1
kind: Feed
name: top_creatives
source: sensortower://ios/ad_intel/creatives/top?category=6014&country=US&network=TikTok&period=weekly&date=7d
use: inspiration
on_change: propose
```

```sh
export ORC_CREDENTIAL_SENSORTOWER=...   # your API token, from Account Settings in Sensor Tower
orc init          # installs the plugin and shows what it asks for
orc feed update   # pins each feed's first snapshot in orc.lock
```

`orc init` asks you to approve what the plugin may do:
- **Hosts:** `api.sensortower.com`.
- **Credential:** `sensortower`, your API token, sent by orc as the `auth_token` query parameter.

The plugin never sees the token, and it is never written to `orc.lock`. A source that holds an
`auth_token` is refused, so a token pasted into a project does not get committed.

## Sources

A source names a Sensor Tower API endpoint and its parameters, as Sensor Tower documents them:

```text
sensortower://<platform>/<endpoint>?<parameters>
GET https://api.sensortower.com/v1/<platform>/<endpoint>?<parameters>
```

`<platform>` is `ios`, `android` or `unified`. Any read endpoint your plan includes works. These
are the ones made for feeds:

| Feed | Source |
| --- | --- |
| Top ad creatives | `sensortower://ios/ad_intel/creatives/top?category=6014&country=US&network=TikTok&period=weekly&date=7d` |
| Top advertisers | `sensortower://ios/ad_intel/top_apps?role=advertisers&category=6014&country=US&network=TikTok&period=weekly&date=7d` |
| Store chart | `sensortower://ios/ranking?category=6014&chart_type=topfreeapplications&country=US&date=today` |
| Top apps by downloads | `sensortower://ios/sales_report_estimates_comparison_attributes?measure=units&comparison_attribute=absolute&time_range=week&category=6014&regions=US&date=7d&limit=25` |

`date`, `start_date` and `end_date` take a date (`2026-12-01`), or a date relative to the day the
feed is fetched, in UTC: `today`, `yesterday`, `7d` (7 days ago) or `4w` (4 weeks ago). With a
relative date, a feed follows the market: each fetch asks for the latest period, and `on_change`
decides when a new snapshot replaces the pinned one. Sensor Tower may expect a weekly or monthly
period to start on a particular day; if a relative date is refused, pin the date.

The plugin reads one page: set `limit` for the number of items.

## Snapshots

A list response becomes a list of items: each keeps Sensor Tower's fields, and gains a string `id`
and its `rank` (1 for the first) in the response, so a reference can select one:

| Endpoint | List | `id` |
| --- | --- | --- |
| `ad_intel/creatives/top`, `ad_intel/creatives` | `ad_units` | The ad unit's `id`; its `creatives` hold the media URLs |
| `ad_intel/top_apps` | `apps` | `app_id` |
| `ranking` | `ranking` | The app ID |
| `sales_report_estimates_comparison_attributes`, `top_and_trending/*` | the list, or `data` | `app_id`, else `unified_app_id` |

```yaml
# An asset inspired by the top creative this week
version: orc/v1
kind: Asset
name: hook_test
recipe: video.ad
from: feed.top_creatives#5f2a01
```

An item that appears twice, such as an app with a row per country, is refused: narrow the source
to one country, platform or network. Any other response is the snapshot as it is, and
`feed.<name>.<field>` reads a value from it.

## Errors

A feed that cannot be fetched keeps its pinned snapshot, and orc says why. A rejected token
(401), an endpoint outside your plan (403) and refused parameters (422, with Sensor Tower's
message) are reported; rate limits (429) and server errors are retried.

## Develop

```sh
mise install
go test ./...          # unit tests, and the plugin inside orc against a fake of Sensor Tower
GOOS=wasip1 GOARCH=wasm go build -buildmode=c-shared -o plugin.wasm .
```

Tests never call Sensor Tower. To try a source against your account, point a project's
`plugins.sensortower` at `path: plugin.wasm`.

## License

[Apache License 2.0](LICENSE).
