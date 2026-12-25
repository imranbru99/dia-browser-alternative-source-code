<p align="center"><img src="web/static/icon.svg" width="72" alt="Casement logo"></p>
<h1 align="center">Casement: self-hosted Dia browser alternative in Go</h1>
<p align="center">Ask questions across your open tabs, on your own server, from the browser you already use.<br>Full source code: server, browser extension, public site, team roles, billing, support desk and admin.</p>

![An answer from three saved tabs, with the number of the tab after each statement](docs/screenshots/answer.jpg)

**Casement is not a browser.** It is a companion for Chrome, Edge, Brave and other browsers. A small extension sends the pages you choose to your server, and the server answers from them. Browsers without the extension can use a bookmark button.

## What it does

- **Ask several tabs at once**: choose up to 12 saved pages; every statement carries the number of its tab
- **Skills**: summarise, compare, list figures, outline and explain with one click, or write your own command for the team
- **Tab sessions**: save the tabs of a window under a name, close them and open the whole set again later
- **Readable copies**: the text of a page without menus, scripts and forms, kept even if the original disappears
- **Highlights** with notes, made in the browser or in the saved copy, with search and Markdown export
- **Full-text search** over everything you chose to save
- **Private by default**: pages, sessions, highlights and questions belong to one person; pages and sessions can be shared with the workspace
- **Blocked sites**: managers list banks, mail and other sites whose pages are never saved
- **Follow-up questions**, answers that appear while they are written, and a stop button

### Without a language model

Casement stays useful. *Summarise* picks key sentences by word frequency, *Compare* builds a table of length, typical words and key sentences, *Figures and dates* lists sentences with numbers, *Outline* shows the headings, and a question returns the closest passages. These are simple rules, not written answers.

## Screenshots

| Choose tabs | Compare without a model |
| --- | --- |
| ![Choosing tabs](docs/screenshots/ask.jpg) | ![Comparison table](docs/screenshots/compare.jpg) |

| Saved copy with highlights | Sessions |
| --- | --- |
| ![Readable page](docs/screenshots/page.jpg) | ![Tab sessions](docs/screenshots/sessions.jpg) |

| Connect a browser | Highlights |
| --- | --- |
| ![Connect page](docs/screenshots/connect.jpg) | ![Highlights](docs/screenshots/highlights.jpg) |

| Public site | Mobile | Extension |
| --- | --- | --- |
| ![Home page](docs/screenshots/home.jpg) | <img src="docs/screenshots/mobile.jpg" width="230" alt="Answer on a phone"> | <img src="docs/screenshots/extension.png" width="230" alt="Extension popup"> |

The pages and the first answers in the demo workspace are invented samples.

## The browser extension

The extension is in [`extension/`](extension) as plain JavaScript without a build step.

1. Open `chrome://extensions`, turn on **Developer mode** and choose **Load unpacked**. Select the `extension` folder, or the unpacked download from **Connect** in the app.
2. In Casement open **Connect** and create a key.
3. Click the extension, choose **Connection**, and enter the address of your server and the key.

| Permission | Why |
| --- | --- |
| `activeTab`, `scripting` | Read the current page, only after you click a button |
| `storage` | Remember the server address and the key |
| Your server address (asked once) | Send pages to your own server, and to no other |
| `tabs` (asked when you first save a session) | Read titles and addresses of the open tabs |

There is no background script and no access to all sites. The key can add pages, highlights and sessions. It cannot read, change or delete anything.

The bookmark button under **Connect** works without installation. It opens a form with the page filled in and stores nothing before you press Save.

## API example

```bash
curl -X POST http://127.0.0.1:8080/api/v1/pages \
  -H "Authorization: Bearer $API_KEY" \
  -d '{"url": "https://example.com/article"}'

curl -X POST http://127.0.0.1:8080/api/v1/ask \
  -H "Authorization: Bearer $API_KEY" \
  -d '{"question": "Which one is cheaper?", "pages": [1, 2]}'
```

The reply contains `answer`, `thread`, `tabs` and `passages`. Send `thread` to ask a follow-up, or `skill` to run a saved command.

## Business features in every workspace

| Area | What is included |
| --- | --- |
| Public site | Home, features, pricing, about, FAQ, blog, contact, status, API docs, terms, privacy, sitemap |
| Accounts | Sign-up, sign-in, password reset, device list, rate limits |
| Teams | Several workspaces per user, email invitations, seat limits |
| Billing | Plans with enforced limits, invoices, manual payment approval, Stripe Checkout with signed webhooks |
| Support | Ticket threads between customers and staff |
| API | REST API, scoped keys (read-only or read and write), 120 requests a minute per key |
| Data | Search, filters and CSV export in every module |
| Administration | Users, workspaces, invoices, support desk, messages, blog, email log, audit log, settings |
| Live updates | Notifications over server-sent events |

## Roles

| Role | Access |
| --- | --- |
| Owner | Everything in the workspace, including plan and payments |
| Manager | Also team, API keys, model connection, blocked sites, activity log, stop sharing |
| Editor | Also share pages and sessions, and write skills |
| Viewer | Save own pages and sessions, ask, read and export what is shared |
| Support (platform) | Users and workspaces (read), tickets, contact messages |
| Administrator (platform) | The whole installation |

## Quick start

You need Go 1.27 or newer, or Docker.

```bash
git clone https://github.com/imranbru99/dia-browser-alternative-source-code.git
cd dia-browser-alternative-source-code
go run . -demo
```

Open http://127.0.0.1:8080 and sign in with `owner@demo.test` and `demo-pass-2026`. The same password works for `admin@`, `support@`, `manager@`, `editor@` and `viewer@demo.test`. The `-demo` flag is for local testing only.

### Production

```bash
cp .env.example .env
# set BASE_URL, ADMIN_EMAIL and ADMIN_PASSWORD in .env
docker compose up -d --build
```

Put a reverse proxy with HTTPS in front of port 8080 and set `TRUST_PROXY=true` in `.env`, so that limits count each visitor and not the proxy. The proxy has to add the visitor's address to `X-Forwarded-For`, and port 8080 should be reachable only through it. Back up the `data` volume: it holds the database and the encryption key.

## Connecting a language model

Casement works with any endpoint that follows the OpenAI chat format: OpenAI, OpenRouter, Groq, Mistral, or a local model through Ollama, LM Studio or vLLM. Only the text of the tabs chosen for a question is sent, together with the earlier messages of that question. Long pages are reduced to their beginning and the best matching passages. The release checks used a stand-in for the model, so try your own model before you rely on it.

Set it for the whole server with `LLM_BASE_URL`, `LLM_API_KEY` and `LLM_MODEL`, or per workspace under **Settings**. Keys are stored encrypted with AES-GCM.

To let workspaces use a model on a private address, set `ALLOW_PRIVATE_NETWORK=true`. It is off by default so that users cannot reach your internal network.

## Technology

- Go with the standard library HTTP server, router and templates
- SQLite in WAL mode through a pure Go driver, so there is no CGO and no separate database
- Server-rendered pages with a small amount of plain JavaScript, no front-end build step
- One binary with every template and asset embedded
- PBKDF2 password hashing, cross-origin request protection, content security policy, private-address blocking for outgoing requests

```
main.go              start-up and shutdown
internal/platform    accounts, roles, billing, support, administration, module engine
internal/agent       model client and network safety
internal/app         product modules
web                  templates, styles, scripts
extension            browser extension
```

Run the checks with `go vet ./... && go test ./...`.

## Known limits

- The extension was checked in Chrome 159. Edge, Brave and other browsers of the family should work but were not tested. There is no Firefox version of the extension.
- Saving a session stores titles and addresses. The server can then read public pages. Pages behind a sign-in have to be saved one by one with the extension.
- PDF files, images and video transcripts are not read.
- For the bookmark button, sign in to Casement first. Text that a site hides with its style sheet can end up in the copy.
- When you stop sharing a page, answers that colleagues already received keep their text.
- One server process per database. SQLite suits small and medium teams, not multi-server clusters.
- Paid plans last one month and are renewed by a new payment. There is no automatic card renewal.
- The Docker files are provided as a starting point and were not run in the release checks.
- Stripe and email need your own accounts and keys. Test them with your credentials before launch.
- The terms and privacy pages are templates and need legal review.

## License

[MIT](LICENSE)

## Notice

Casement is an independent project with its own code and design. It is not affiliated with, endorsed by or connected to Dia or The Browser Company. Those names belong to their owners and are used here only to describe the kind of product.

Save only pages that you are allowed to copy, and respect the terms of the sites you use.

## Contact

Built and maintained by **Imran Ahmed**. For custom development, installation, integrations or a tailored version of this project:

- Contact: https://imrandev.bd/contact
- Website: https://imrandev.bd
- GitHub: https://github.com/imranbru99
