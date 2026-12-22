# Keys and sign-ins

> Where do your API keys and your plan's sign-in go, and can an agent or the code it runs read them? Here is who holds each sign-in, who sends it to the provider, and what Bento reads on the way.

Page: https://bento.threedots.tech/docs/how-it-works/keys-and-sign-ins/

## In short {#in-short}

No key of a Bento account reaches an agent, in a sandbox or out of one. The agent holds a stand-in, a fixed string that is no key, and Bento’s proxy puts the real key on each request outside the sandbox. A Claude plan is the one exception: claude signs in itself, where it runs.

| Account                                                              | The agent holds                                    | Who holds the real sign-in                    | Who sends it to the provider                                 |
| -------------------------------------------------------------------- | -------------------------------------------------- | --------------------------------------------- | ------------------------------------------------------------ |
| An API key (Anthropic, OpenAI)                                       | A stand-in                                         | Bento, on this Mac                            | Bento’s proxy                                                |
| A gateway (OpenRouter, LiteLLM, your own)                            | A stand-in                                         | Bento, on this Mac                            | Bento’s proxy, to the gateway’s address, model requests only |
| A ChatGPT plan (Codex)                                               | A stand-in                                         | Bento, in a Codex home of its own on this Mac | Bento’s proxy                                                |
| A Claude plan (Claude Code)                                          | The sign-in itself                                 | claude, where the agent runs                  | claude. Bento’s proxy passes the request on unchanged        |
| This Mac’s sign-in, the one `claude` or `codex` has in your terminal | Claude Code: the sign-in itself. Codex: a stand-in | claude or Codex, as in your terminal          | Claude Code: claude. Codex: Bento’s proxy                    |

Project secrets from `sandbox.secrets` are a different thing, with rules of their own (*Secrets in a sandbox*). Bento’s MCP proxy adds an MCP server’s credential, and the agent holds none (*The MCP proxy*).

## Follow a request {#follow-a-request}

Pick an account and step through one model request from a sandbox on this Mac.



**On an API key**

* In the sandbox: **Agent (Claude Code)**. Holds a stand-in, `bento-puts-this-macs-sign-in-here`
* On your Mac: **Bento's proxy**. Holds the account's key
* Outside: **Anthropic's API**. Receives the key

1. Agent (Claude Code) → Bento's proxy: Model request, with the stand-in. The agent sends its model request through Bento's proxy, like all its HTTPS, with the stand-in where a key would go. The proxy's address carries this tab's own token, which tells Bento which tab is asking.
2. Bento's proxy: Checks the call. Bento's proxy opens the connection to `api.anthropic.com` with a certificate of Bento's own. It refuses four kinds of call on an agent's key: creating an API key, pairing a device, an organization's administration, and an organization's billing.
3. Bento's proxy: Puts the key where the stand-in is. Bento's proxy puts the account's key in place of the stand-in, in the `Authorization` or `X-Api-Key` header only.
4. Bento's proxy → Anthropic's API: Same request, with the key. Bento's proxy sends the request to the account's provider and nowhere else: `api.anthropic.com` for an API key, the gateway's address for a gateway.
5. Anthropic's API → Bento's proxy: Answer. The provider answers. If it refuses the key, Bento's proxy fetches the key again and retries once.
6. Bento's proxy → Agent (Claude Code): Answer. Bento's proxy passes the answer to the agent. The key never entered the sandbox, so nothing there can read it or use it elsewhere.

A model request on an API key or a gateway. The agent holds a stand-in, and Bento's proxy, outside the sandbox, puts the key in its place. While Bento is closed, Bento's daemon on this Mac does the same; in a remote environment, Bento's server there holds the key in its memory.



**On a Claude plan**

* In the sandbox: **Agent (Claude Code)**. Holds the plan's sign-in
* On your Mac: **Bento's proxy**. Holds no token
* Outside: **Anthropic's API**. Receives claude's own sign-in

1. Agent (Claude Code): Signs in itself. claude signs in on Bento's sign-in sheet, once for every sandbox on this Mac. Bento mounts the folder that holds the sign-in into the sandbox, writable, so code in the sandbox can read it.
2. Agent (Claude Code) → Bento's proxy: Model request, with claude's own sign-in. The agent sends its model request through Bento's proxy, like all its HTTPS. The request already carries claude's sign-in.
3. Bento's proxy: Adds nothing. Bento's proxy passes the request on as it came. It adds nothing, removes nothing and refuses nothing, and Bento holds no token of a plan.
4. Bento's proxy → Anthropic's API: Same request, unchanged. Bento's proxy sends the request to `api.anthropic.com`, the only host it opens for a plan.
5. Anthropic's API → Bento's proxy: Answer. The provider answers. Bento's proxy reads the plan's limits from the answer, for the usage meters.
6. Bento's proxy → Agent (Claude Code): Answer. Bento's proxy passes the answer to the agent.

A model request on a Claude plan. claude signs in itself where it runs, and Bento's proxy only passes the request on.

The stand-in is one string, the same for every agent, so knowing it gives nothing. Bento’s proxy tells the tabs apart by a token in the proxy’s address, different for each tab.

## Where sign-ins are kept {#where-sign-ins-are-kept}

| Sign-in                                      | macOS                                                                                                    | Linux                                                                                                                                                                                 |
| -------------------------------------------- | -------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| A key you paste                              | The Keychain, service `bento accounts`, one item per account                                             | The desktop keyring through `secret-tool` (GNOME Keyring, KWallet, KeePassXC). On a machine that never had a keyring: `~/.local/share/bento/secrets.json`, mode 0600 in a 0700 folder |
| A key from a variable, a script or a file    | Nowhere. Bento reads the variable from your login shell, runs the script, or reads the file, on this Mac | The same                                                                                                                                                                              |
| A ChatGPT plan signed in with the browser    | A Codex home of Bento’s own under `~/.config/bento/codex-homes/`. Codex renews it there                  | The same                                                                                                                                                                              |
| A Claude plan, with no sandbox               | claude’s own Keychain item                                                                               | claude’s own `.credentials.json`                                                                                                                                                      |
| A Claude plan, for the sandboxes on this Mac | A folder per account under `~/.config/bento/claude-sessions/`, mode 0700                                 | The same                                                                                                                                                                              |
| This Mac’s sign-in                           | Where your terminal’s `claude` and `codex` keep it. Bento never writes into `~/.codex`                   | The same                                                                                                                                                                              |

Bento writes a key to the Keychain through the standard input of `security`, so no process list shows it. When the Keychain is locked, Bento says “The login Keychain is locked.” On Linux, Bento refuses a `secrets.json` that others can read, until it is 0600.

## Keys by where the agent runs {#keys-by-where-the-agent-runs}

| Where the agent runs                                         | An API key, a gateway or a ChatGPT plan                                                                                 | A Claude plan                                                                                      |
| ------------------------------------------------------------ | ----------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------- |
| This Mac, no sandbox                                         | The agent holds a stand-in, and Bento’s proxy adds the key                                                              | claude’s sign-in on this Mac, as in your terminal                                                  |
| A sandbox on this Mac: the Mac sandbox, Docker, a Private VM | The same. The key stays outside the sandbox                                                                             | One sign-in for every sandbox on this Mac, in a folder those sandboxes read                        |
| A remote environment                                         | Bento hands the key to Bento’s server on that machine. The server keeps it in memory only and adds it to requests there | claude signs in on that machine, in a folder per account. Nothing of the sign-in comes to this Mac |
| This Mac, while Bento is closed                              | Bento’s daemon on this Mac holds each running agent’s key in memory and adds it                                         | No change: claude holds it                                                                         |

With no sandbox the agent runs as you, so the stand-in guards little there: the agent can read what you can read.

A remote environment is another machine, where Bento’s server runs your agents. Bento hands a key over only after you allow it for that machine. The server never writes the key to a file, a log, an argument, a variable or a container, and it forgets every key when it stops. Bento hands them over again on its next connection.

A ChatGPT plan on a remote environment is a sign-in of that machine’s own. You make it on this Mac in Bento’s sign-in sheet, and the server renews it. Bento never copies this Mac’s own Codex sign-in there, because a sign-in that renews in two places signs you out everywhere.

## Claude Code, Codex and OpenCode {#claude-code-codex-and-opencode}

* Claude Code

  * On an API key, claude asks Bento for its key (`apiKeyHelper`), and Bento answers with the stand-in, `bento-puts-this-macs-sign-in-here`. claude keeps Anthropic’s address. Its HTTPS goes through Bento’s proxy, which opens only the connections to `api.anthropic.com`.
  * On a gateway, the stand-in is in `ANTHROPIC_AUTH_TOKEN`, and `ANTHROPIC_BASE_URL` is Bento’s address. Bento’s proxy sends the model’s requests on to the gateway.
  * On a Claude plan, claude holds its own sign-in. `/login` and `/logout` stay claude’s own on every account.
  * `ANTHROPIC_API_KEY`, `ANTHROPIC_AUTH_TOKEN`, `ANTHROPIC_BASE_URL` and `CLAUDE_CODE_OAUTH_TOKEN` from your login shell never reach the agent.

* Codex

  * Every account runs on a stand-in, a ChatGPT plan too. Codex sends its model requests to an address of Bento’s that carries the tab’s token. Bento’s proxy accepts model requests and model listing there, and nothing else.
  * Codex starts in a private home with no `auth.json`. `OPENAI_API_KEY` and `CODEX_API_KEY` from your login shell never reach the agent.
  * Codex’s own sign-in and sign-out in a tab change nothing. Bento answers them itself, and a connection to `auth.openai.com` gets a 403. The note reads: “signs in through bento with ‹account›; its own sign-out can’t change that.”

* OpenCode

  * OpenCode runs Anthropic’s and OpenAI’s models on your API key and gateway accounts, one per provider, with the stand-in `bento-puts-the-accounts-key-here`. Bento’s proxy binds each provider’s requests to that provider’s account and refuses a request for the other provider’s route.
  * **A Claude plan can’t run OpenCode**, and a ChatGPT plan isn’t offered to it.
  * Every other provider runs on OpenCode’s own sign-in (`/connect`), and Bento doesn’t count its spending. In a sandbox on this Mac, your OpenCode account (Zen, Go) works through Bento’s proxy with a stand-in.
  * OpenCode’s own API keys enter sandboxes and remote environments only with **Use in sandboxes and on remote environments** switched on. A browser sign-in (GitHub Copilot, ChatGPT) never leaves this Mac.

## The Claude plan exception {#the-claude-plan-exception}

Bento keeps each provider’s terms in mind, and that is why a Claude plan and a ChatGPT plan are set up differently. Bento held a Claude plan’s token itself at first, and its copy and claude’s own session drifted apart.

So claude signs in once per place: on this Mac, once for all the sandboxes on this Mac, and once on each remote environment. The first start in a sandbox waits for you on a sign-in sheet, for up to 10 minutes. Settings › Accounts has a row per place, with **Sign In…** and **Sign Out**. Of the sign-in, Bento reads only who is signed in, with `claude auth status`.

A Claude plan signs in inside the sandbox, so code there can read that sign-in, and one sign-in serves every sandbox on this Mac. For a repository you don’t trust, pick an API key account in Space Settings › Agent › Account.

![The sheet Sign in to Personal for sandboxes on this Mac, with claude auth login running in it.](/assets/docs/shots/how-it-works/keys-and-sign-ins/sign-in-sheet-sandboxes.webp)

The sign-in sheet for sandboxes says who will use the sign-in and that an agent there can read it.

## Calls the proxy refuses {#calls-the-proxy-refuses}

Bento’s proxy checks each request that carries the stand-in before it adds the key.

| The agent’s key can’t be used for                              | The agent reads                                                                      |
| -------------------------------------------------------------- | ------------------------------------------------------------------------------------ |
| Creating an API key                                            | `bento doesn't let an agent's key be used for creating an API key (‹METHOD› ‹path›)` |
| Pairing a device                                               | The same, with `pairing a device`                                                    |
| Changing an organization: any write under `/v1/organizations/` | The same, with `an organization's administration`                                    |
| Changing an organization’s billing                             | The same, with `an organization's billing`                                           |
| Anything but a model request, through a gateway                | `bento passes only the model's requests, not ‹METHOD› ‹path›`                        |
| Anthropic’s route, from a Codex tab                            | `bento: this tab has no Anthropic account through bento`                             |

The key goes into the `Authorization` or `X-Api-Key` header only, to the account’s provider only, and over HTTPS only (plain HTTP only to this machine’s own loopback, for a local gateway). When the provider refuses a key, Bento’s proxy fetches the key again and retries once. After that one balloon per account names every agent the key failed for.

### Built to stop

* **Reading your API key in a sandbox**Only the stand-in is there: no variable, file or folder in the sandbox holds the key.
* **Using your key somewhere else**Bento's proxy puts the key on requests to the account's provider and to no other host.
* **Making a new key with yours**The proxy refuses key creation, device pairing, and writes to an organization and its billing.
* **A key in a log or a process list**A key never enters Bento's state file or a log, and Bento writes it to the Keychain through standard input.

### Not built to stop

* **Spending the account from inside**The stand-in works through Bento, so code the agent runs can send model requests as the agent does. A budget caps what an agent spends.
* **A key you pass in yourself**A value from `sandbox.secrets` or `sandbox.env` that an agent gets, and an OpenCode key copied with the switch, are real inside the sandbox.

## Switch an agent’s account {#switch-an-agents-account}

| The move                                                                         | What happens                                                                                                            |
| -------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------- |
| Claude Code or Codex, between API keys, gateways and a ChatGPT plan, on this Mac | The agent’s next request goes on the new account, with no restart. A stream in flight ends on the account it started on |
| To or from a Claude plan                                                         | The agent restarts and resumes its conversation                                                                         |
| An OpenCode agent, any move                                                      | The agent restarts                                                                                                      |
| On a remote environment                                                          | The agent restarts: the server got its key when the agent started                                                       |
| A new key on the same account (pasted again, or a script’s new token)            | Running agents use it at their next request                                                                             |

You pick the account in the usage popup of the status bar, or an agent proposes the move with the `move_to_account` tool. An agent in the middle of a turn asks first: **When Its Turn Ends** or **Now**. Bento never switches an account by itself.

Budgets and pace rules hold a request in the same proxy until the hold is released (*Accounts, usage and budgets*).

![The Claude Code usage popup: the Team row asks When Its Turn Ends or Now.](/assets/docs/shots/how-it-works/keys-and-sign-ins/move-when-turn-ends.webp)

Moving an agent that is in a turn asks whether to move it now or when its turn ends.

## What Bento reads and keeps {#what-bento-reads-and-keeps}

Model requests pass through Bento’s proxy in the clear: it is the party that adds the key. For Claude Code the proxy opens one host, `api.anthropic.com`, with a certificate from a CA that Bento makes on this Mac (`~/.config/bento/agents-ca`). Every other host is a tunnel the proxy doesn’t open, claude’s sign-in hosts included. Codex and OpenCode send their model requests to Bento’s own address.

| Bento’s proxy          | What                                                                                                                                                                            |
| ---------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Reads from each answer | The status, the model, the token counts, the price where a gateway states it, a plan’s limits, an error’s line                                                                  |
| Writes                 | One line per answer in `~/Library/Logs/bento/api.jsonl` (`~/.local/state/bento/api.jsonl` on Linux), and eight weeks of usage by the hour in `usage-record.jsonl`               |
| Never writes           | A prompt, an answer’s text or a key                                                                                                                                             |
| Changes in an answer   | One thing: after the retry, OpenAI’s 401 to a Codex agent becomes Bento’s own line, “‹account› needs a new sign-in: OpenAI refused it (…)”. Every other answer passes untouched |

## What we didn’t pick {#what-we-didnt-pick}

| Alternative                                                    | It would give                                                                                                                                                                               | Why not                                                                                                                                                                                            |
| -------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| The real key in a variable, as in your terminal                | The simplest start: no proxy, and every tool the agent runs finds the key.                                                                                                                  | Everything the agent runs can read the key and use it elsewhere. A key that rotates would need a restart, and a sign-in "would be revoked at its next renewal while Claude Code kept the old one". |
| A Claude plan's token held by Bento and swapped in, like a key | No sign-in inside the sandbox, and one sign-in for every place. Bento worked this way at first.                                                                                             | Bento's copy and claude's own session drifted apart. A plan's sign-in now stays with claude, the provider's own program.                                                                           |
| This Mac's own sign-in copied to a remote environment          | Nothing to sign in to again on the other machine.                                                                                                                                           | A ChatGPT or OpenCode sign-in renews with a token that rotates: "a copy that renews its token signs you out everywhere".                                                                           |
| Docker Sandboxes' credential proxy                             | The same swap: the agent sees a sentinel, and a proxy on the host puts the credential in after the request has left a microVM. It also swaps your own secrets, bound to the hosts you name. | It needs `sbx login` with a Docker account, on Linux, local sandboxes run only on Ubuntu 24.04 or newer with KVM, and its API for other programs is marked experimental.                           |

## Check it yourself {#check-it-yourself}

* On this Mac, ask an agent on a gateway account to run `echo $ANTHROPIC_AUTH_TOKEN`. It prints `bento-puts-this-macs-sign-in-here`.
* Press `Cmd+I` (Ctrl+Shift+I on Linux) on an agent for Get Info and open **Command**. Bento lists every variable it sets, with why. A variable whose name says key, token, secret, password or auth shows as `••••`, and the `apiKeyHelper` line reads “the account’s key, asked of bento”.
* Open an account’s page in Settings › Accounts and click **What the Agent Gets…**. One sentence says what that account’s agents hold. **Test** beside it sends a one-word request, and “the key is never displayed”.
* Read `api.jsonl`. Bento’s proxy writes a line there for every answer it passes on.

![What the agent gets for the OpenRouter account: no agent gets the key, sandbox or not.](/assets/docs/shots/how-it-works/keys-and-sign-ins/gateway-what-the-agent-gets.webp)

What the Agent Gets… on a gateway account shows that each agent holds a stand-in and no agent gets the key.

## Settings {#settings}

| Setting                          | In the app                                                                                 | Key                                                                                                                        |
| -------------------------------- | ------------------------------------------------------------------------------------------ | -------------------------------------------------------------------------------------------------------------------------- |
| An account on this Mac           | Settings › Accounts › Add Account…                                                         | `mac_account.*`. A pasted key, a browser sign-in and a Claude plan are added by hand only                                  |
| The account for new agents       | Settings › Accounts › Use for New Agents                                                   | `default_account.claude`, `default_account.codex`, `default_account.opencode.anthropic`, `default_account.opencode.openai` |
| A space’s account                | Space Settings › Agent › Account                                                           | `account` in `.bento/space.yml` or `.bento/space.local.yml`                                                                |
| A repository’s own account       | Space Settings › Agent › Account of this repository                                        | `accounts`. The file says how to get the key, with a script on your Mac. It never holds the key                            |
| OpenCode’s API keys in sandboxes | Settings › Accounts › OpenCode's own sign-in › Use in sandboxes and on remote environments | `opencode.sign_in_in_sandboxes`                                                                                            |
