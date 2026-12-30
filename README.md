# House Rules

Screen time for a child's Windows PC that a parent controls from any phone.

- Games stay locked until chores and homework are approved
- Daily limits for each game, and requests for more time
- Set times for the internet and the PC to turn off
- Internet off, pause games and turn off the PC, right now

The child sees a **My Time** page with their list, time left and what is locked. It isn't hidden, and it doesn't record screens, messages or browsing. The parent sees time per game and the names of programs that have run.

## Status

The rules and dashboard are tested end to end against a simulated PC. **The Windows service and installer have not yet been tested on a real PC.** In particular, check that "Internet off" blocks the child's account.

## Set up your own

Each family hosts its own dashboard. There is no shared server and no ready-made installer, because the installer contains your dashboard's address.

1. Deploy this repository to [Netlify](https://www.netlify.com/).
2. Add an environment variable `SETUP_CODE` with a long random value, using letters and digits, then deploy again. Keep it private: it sets and resets the parent passcode.
3. On Linux with Go and `makensis`, run `./build.sh https://your-site.netlify.app`. This makes `dist/House-Rules-Setup.exe`.
4. Open your dashboard, enter the setup code, choose a passcode and get a pairing code.
5. Run the installer on the child's PC as an administrator and type the pairing code.
6. Choose the child's Windows account on the dashboard. It must be a **standard** account: an administrator can remove House Rules.

Never publish the installer you build.

## Limits

There are no phone alerts. It covers one PC, and not games played in a browser.

## Code

- `site/`, `core.mjs`, `netlify/`: dashboard and server, with data in Netlify Blobs
- `agent/`: the Windows service, in Go
- `installer/`: the NSIS installer

```sh
npm install
cd agent && go test . && go build -o /tmp/hr-sim . && cd ..
node test/e2e.cjs   # needs Playwright
```

## License

MIT. Built with Claude.
