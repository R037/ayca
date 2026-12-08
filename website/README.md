# AYCA website Worker

The `ayca-site` Worker serves `../site` at https://ayca.roelnuyts.com/.
It uses a custom domain, `ayca.roelnuyts.com`, which `wrangler deploy`
creates in the `roelnuyts.com` zone. The same `site/` folder is served as
plain static files on the tailnet.

Run the tests from the repository root:

```sh
node --test website/test/worker.test.mjs
```

## Deployment

Set `CLOUDFLARE_API_TOKEN` and `CLOUDFLARE_ACCOUNT_ID` in the environment.
The API token needs these permissions.

- Account › Workers Scripts: Edit
- Zone `roelnuyts.com` › Workers Routes: Edit
- Zone `roelnuyts.com` › DNS: Edit

From the repository root, run:

```sh
cd website && npx wrangler deploy
```

From `website/`, set the GoatCounter API token secret. The token needs
count permission.

```sh
npx wrangler secret put GOATCOUNTER_TOKEN
```

## Analytics

The Worker sends page views to GoatCounter server-side, with no tracking
script or cookies. The analytics backend lives on clawy in
`~/Work/services/ayca-analytics`. It runs GoatCounter and a gate that allows
only `POST /api/v0/count`. The `ayca-stats` Cloudflare tunnel exposes the
gate at `stats.roelnuyts.com`. GoatCounter uses the IP address to derive a
session hash without storing the address. A view counts only for a GET
that returns 200 HTML, is not a prefetch and sends `Sec-Fetch-Dest: document`
(browsers do on navigation; most scanners posing as Chrome don't).
