# home-dashboard

**Your home network on one page, in front of a neon pixel-art street.**

A self-hosted start page that also tells you how things are at home: what is
down, what electricity costs right now, how busy the internet connection is and
who just joined the wifi.

![The dashboard with example data: links, todos and pull requests on the left, status checks in the middle, electricity prices and internet traffic on the right, over a pixel-art city street at night](docs/dashboard.png)

## What it shows

- **Links and bookmarks**: grouped, searchable with `/`, and edited and sorted
  on the page itself.
- **Status checks**: HTTP, TCP and SSH, with latency and uptime, plus optional
  CPU, RAM and disk use over SNMPv3.
- **Electricity prices**: today's and tomorrow's Finnish spot prices, and the
  cheapest hours to run the dishwasher.
- **MikroTik router**: internet traffic, wifi clients and new devices on the
  network. It only ever reads.
- **GitHub pull requests**: what is open across your accounts, ready-to-merge
  first.
- **Todos**: with priorities and due dates.

Public IP, MAC addresses and private repositories stay blurred until you click
them, for when someone looks over your shoulder.

## Try it

You need [Podman](https://podman.io) and `podman-compose`. The demo brings its
own fake router, prices and pull requests, so there is nothing to configure:

```
git clone https://github.com/Sigurs/home-dashboard.git
cd home-dashboard
./build.sh up
```

Open <http://localhost:8080>, and stop it with `./build.sh down`.

After changing the page, `./build.sh visual` takes screenshots of it with mock
data and checks the layout.

To connect it to your own network, follow the [setup guide](docs/guide.md).

> The page has no login. Keep it on your home network or behind something that
> has one.

## Under the hood

One Go binary with server-rendered HTML and a little plain JavaScript, backed by
PostgreSQL. The container image is under 30 MB and runs as a non-root user.

## License

Licensed under the [Apache License 2.0](LICENSE). Redistributions and
derivative works must keep the attribution in [NOTICE](NOTICE).
