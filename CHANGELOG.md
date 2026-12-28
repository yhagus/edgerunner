# v0.1.0

#### Notable changes

**Upgrade**
* This is the first release, so there is nothing to upgrade from. Commits marked **breaking** below changed the API before this release. Start with the [quick start](https://github.com/yhagus/edgerunner/blob/v0.1.0/README.md#quick-start): you need Docker with Compose and OpenSSL, and `docker compose up -d --wait` starts the API, the dashboard, their dependencies and the runner image – [6270c70](https://github.com/yhagus/edgerunner/commit/6270c70e7f6a54d94859e1db0dec5e072487b63f)
* Run Edgerunner only on a trusted Docker host. The server starts a container for every agent turn and Test Run, which gives it full control of your Docker Engine. Runners reach public addresses only, until you list private ones in `RUNNER_ALLOWED_NETWORKS`. On hosts with AppArmor, runners start with `apparmor=unconfined`; SELinux is not supported yet ([runner host](https://github.com/yhagus/edgerunner/blob/v0.1.0/docs/README.md#runner-host)) – [de3a819](https://github.com/yhagus/edgerunner/commit/de3a819dd6a6d2108d77d850a9ad7e8fb5e328bf)
* Set five distinct random values in `.env` before the first start (`JWT_SECRET`, `OUTBOX_ENCRYPTION_KEY`, `SECRETS_ENCRYPTION_KEY`, `DB_PASSWORD`, `SEED_ADMIN_PASSWORD`). Keep `.env` private and back up both encryption keys: losing one makes pending mail or stored credentials unreadable – [6b2199c](https://github.com/yhagus/edgerunner/commit/6b2199cc8d0709c498b1fa4b9c47a5dc652642a7)
* The server never changes the database schema by itself. With the Compose quick start, run `docker compose exec app make db-migrate` and then `docker compose exec app make db-seed` after `docker compose up -d --wait`; without Compose, run `make db-migrate` and then `make db-seed`. Set `SEED_ADMIN_EMAIL` and `SEED_ADMIN_PASSWORD` before the first seed.
* The server does not pull the runner image. `docker compose up` builds it when it is missing; outside Compose, run `make runner-image` on the Docker host before the first start. Rebuild it with each release (`docker compose build runner` or `make runner-image`), because server and image must speak the same protocol version. The image pins Claude Code, Playwright and its packages – [91fbe7b](https://github.com/yhagus/edgerunner/commit/91fbe7b5f1a1f666b2eace07afeff0b7a369b8d0), [97e7dbf](https://github.com/yhagus/edgerunner/commit/97e7dbfd178b268538a9cec3081fcfa02a842ad3), [fff7218](https://github.com/yhagus/edgerunner/commit/fff72185302fd0e2df494e3a189cf1a0c5eb4fb3)
* The Compose setup is for development. For production, build the server image with `make image`; it does not include the dashboard. Under `APP_ENV=production` the server refuses missing secrets, placeholders and development defaults ([production image](https://github.com/yhagus/edgerunner/blob/v0.1.0/docs/README.md#production-image)) – [65dc531](https://github.com/yhagus/edgerunner/commit/65dc531ba35f9a5ba2f960935d3ae72609444e82)
* Edgerunner stores personal data: accounts, login sessions, audit records with client IP addresses (never deleted automatically) and usage records that outlive the user. Screenshots and videos can show credentials and personal data from your pages, so use test accounts.

**Projects and Tracked Repositories**
* Create Projects and register read-only Git repositories over HTTPS or SSH with stored Git Credentials. An access token is bound to one host, and mirrors sync on a schedule and on request – [984700f](https://github.com/yhagus/edgerunner/commit/984700f4b694cce1e743f21a75379b5285067b7d), [17d7554](https://github.com/yhagus/edgerunner/commit/17d75545b68303ac90bd591243ee32a6d45d4d23), [47576a1](https://github.com/yhagus/edgerunner/commit/47576a1434cbc203abed259f46d338c46d0f6103), [4a70144](https://github.com/yhagus/edgerunner/commit/4a70144cb6ba78c24d88c011ecbf6d0f9aaae89b), [9bad00e](https://github.com/yhagus/edgerunner/commit/9bad00e60563857a9548e465df427e210fdc928a), [3864dbb](https://github.com/yhagus/edgerunner/commit/3864dbb9f5169b3aa7d7248e851ec6ccea7af928), [0f4dc64](https://github.com/yhagus/edgerunner/commit/0f4dc64805e17bbcdc9306b046f5b834816211d5)
* Browse branches, commits, files, diffs and comparisons in the repository explorer, with search, syntax highlighting and deep links to lines of code. Browsing stays consistent while a sync runs – [9949480](https://github.com/yhagus/edgerunner/commit/9949480cbe3c1766d6431f7ac9da428588c410d1), [4b35fed](https://github.com/yhagus/edgerunner/commit/4b35fedcc8e970d8177e04d2df5cb69cecb80166), [36b036e](https://github.com/yhagus/edgerunner/commit/36b036e1220270408980548eb1a2b16d9ba2f7e0), [467029f](https://github.com/yhagus/edgerunner/commit/467029f6ce3d9a93c45c4d617af3d5d6f2923e33), [48cc70c](https://github.com/yhagus/edgerunner/commit/48cc70c5e514c43dc71a0d43f2bc9ec96befcfd6), [7371951](https://github.com/yhagus/edgerunner/commit/73719510263420dbc6b5b90b4854e01eaec665ee), [484ed3b](https://github.com/yhagus/edgerunner/commit/484ed3bf29fe25a9b96db2546be9c25491b648fc), [9a4fcf5](https://github.com/yhagus/edgerunner/commit/9a4fcf5d77c83aee312fe42edf678022dc728a5b), [1de37b7](https://github.com/yhagus/edgerunner/commit/1de37b79dcf6a57f5996ef918748f6b0f116d40d), [ae56bf3](https://github.com/yhagus/edgerunner/commit/ae56bf30fa62b8e85990d2d187b44ab61b35f7db), [385aee6](https://github.com/yhagus/edgerunner/commit/385aee63285f2ed4b8682fff602832c4ea7143df)

**Target Environments**
* Define the web and API base URLs of each deployment you test, and map each one to the branch of every Tracked Repository that is deployed there. Runs and chats pin exact commits – [81fd638](https://github.com/yhagus/edgerunner/commit/81fd6384fe417df08d7020c3bf8d540db51907a5), [835bff1](https://github.com/yhagus/edgerunner/commit/835bff1b83cacb1403e2f9ec43d013409200bc92), [daa57fa](https://github.com/yhagus/edgerunner/commit/daa57fa24f7fa622e4afb1e97c2c920231d35c99), [a28e935](https://github.com/yhagus/edgerunner/commit/a28e9357171834edc697a239c2185d47fa3a703f), [262886b](https://github.com/yhagus/edgerunner/commit/262886bdbbcfa8ac9b7ef4d83b1dd88d851373d9), [daacaba](https://github.com/yhagus/edgerunner/commit/daacaba0265bdf3b9ef52b93251c882e2a783277), [e8efa56](https://github.com/yhagus/edgerunner/commit/e8efa562d745c1b0c45c7c32d76e304d40895f92)
* Store write-only Environment Secrets per Target Environment. Tests read them as environment variables; the agent sees only their names – [3c0c8be](https://github.com/yhagus/edgerunner/commit/3c0c8be9da55b42c9f7d52f0af160d094914ad24), [8bfa342](https://github.com/yhagus/edgerunner/commit/8bfa342d134f5f75893bced750ba91d57ebf4fa7)

**QA Assets, Scenarios and Test Specs**
* Each Project starts with runnable example tests in a versioned QA Asset repository. Edit files in the dashboard, see the history and who made each change, and revert a commit; changes from agent turns are committed too – [bd385e4](https://github.com/yhagus/edgerunner/commit/bd385e47ad39e54477eb49ed96bf9c60aca1cd34), [0b7509b](https://github.com/yhagus/edgerunner/commit/0b7509b0576ce9348c7fbd3620329b9c4824befb), [e6471b4](https://github.com/yhagus/edgerunner/commit/e6471b4d0510e4f633ca909fe46410dbe5f15d11), [b9921c9](https://github.com/yhagus/edgerunner/commit/b9921c9b0dea97bf8d3b04b326070385f22bb5f2), [743f2c5](https://github.com/yhagus/edgerunner/commit/743f2c58872ac534dc855823e8bc56f473f7b313), [868f0ae](https://github.com/yhagus/edgerunner/commit/868f0ae6d77d36112a1f36b486c0fbb8f3f5ad4b)
* Browse Scenarios with their cases, and filter and run Test Specs by kind and tag – [5335286](https://github.com/yhagus/edgerunner/commit/5335286f403561834b369899d8f8c3efc0420d5d), [0983e3d](https://github.com/yhagus/edgerunner/commit/0983e3d8ae31bde2f13e501e2b5c5e6710022e5e), [f030f65](https://github.com/yhagus/edgerunner/commit/f030f65e529f63d50afa0417e20bc716ed8e2714), [0e7fd3d](https://github.com/yhagus/edgerunner/commit/0e7fd3de50534149a531caf34141cab1b73b1050), [13fe371](https://github.com/yhagus/edgerunner/commit/13fe371ef88568fcd2cd051de72648e3a7d08686)

**Chat Threads and the agent**
* Ask the agent to explore a page or turn a scenario into a test your team can edit. Chat Threads are shared in a Project, stream answers and tool calls live, and keep the conversation across turns and users, one turn at a time – [a11c81f](https://github.com/yhagus/edgerunner/commit/a11c81f7adcc916ee62e6afef9709a530e4b33ea), [22b7ef3](https://github.com/yhagus/edgerunner/commit/22b7ef3f213b99e484cff0ee89377fe9e77e62dc), [cf892e9](https://github.com/yhagus/edgerunner/commit/cf892e9dbc734e874be1849c287d53050c8d2b91), [89bf365](https://github.com/yhagus/edgerunner/commit/89bf36542a47a600b2bd63e6f8dd15ea323cad18), [22f1bb0](https://github.com/yhagus/edgerunner/commit/22f1bb0103f2540ce3b0a3b4a4e28aa441ce6afd), [560875b](https://github.com/yhagus/edgerunner/commit/560875b8c3ad8b77813a7241fc01a7229a668232), [7c8175a](https://github.com/yhagus/edgerunner/commit/7c8175a81f1cbb77aa320923a4392d295c75dd01)
* The agent reads Git history and cites product code by folder and lines – [f719c19](https://github.com/yhagus/edgerunner/commit/f719c193120edadcacd697dd528235db8bf11305), [cea79a1](https://github.com/yhagus/edgerunner/commit/cea79a11c553fe2f122d253103320d33a7e91225)
* The chat keeps your reading place, recovers its live stream, shows the turn of a teammate who was faster, keeps forms open until the server answers and says when a conversation could not be saved – [4d281f7](https://github.com/yhagus/edgerunner/commit/4d281f731967aa9a0a0679308f16b6148bc8b1b6), [465c57e](https://github.com/yhagus/edgerunner/commit/465c57ee004d3cf24946c2adf4ea9742c5f4ca72), [909460a](https://github.com/yhagus/edgerunner/commit/909460a055b80158c8d2a9e28d8bdbdf16eb72ad), [f9bf296](https://github.com/yhagus/edgerunner/commit/f9bf296532e6b0268bdb5d5e455a068540c64cd3), [89e3e64](https://github.com/yhagus/edgerunner/commit/89e3e64c7f3bac29b9f6d10de7f6e8abc89f5bb5), [3413d4d](https://github.com/yhagus/edgerunner/commit/3413d4d5bf58266c236246229ff51bc938e3c68b)

**Auth Profiles, Agent Profiles and the MCP Catalog**
* Add your AI provider as an Auth Profile, shared by the team or private to you, with its endpoint, token and allowed models. Tokens are never returned, and endpoints are validated – [c838562](https://github.com/yhagus/edgerunner/commit/c838562c1e32a78fa0e3e8b6bb94c76be24a090f), [7420c31](https://github.com/yhagus/edgerunner/commit/7420c3195669510ccf9e1ff64bb684e483a54490), [10c1925](https://github.com/yhagus/edgerunner/commit/10c1925b37d96c84e5e976a1ca9f172efbbbf730), [e9c8d7f](https://github.com/yhagus/edgerunner/commit/e9c8d7fbc8af5f9429691ea3f5b722f3e9a09379), [012b4d5](https://github.com/yhagus/edgerunner/commit/012b4d594dcd245ba06b6a84137ecf66b5f73b79), [88636a7](https://github.com/yhagus/edgerunner/commit/88636a7731b016fe2d15e771f2a595d7d3390a65)
* Shape the agent with your own Agent Profile: extra instructions, Skills and remote MCP servers – [0b09d32](https://github.com/yhagus/edgerunner/commit/0b09d324b5e2a2533279607dd7aaa0975a02f6b4), [df4ecc3](https://github.com/yhagus/edgerunner/commit/df4ecc3cd1fff8260d2c2cf65c21578826bed3ab), [cde23be](https://github.com/yhagus/edgerunner/commit/cde23be98046ac657ae4edf15f4e0b629e69b582), [6986e52](https://github.com/yhagus/edgerunner/commit/6986e52db3d621f8320e736e8674e0ff02e4b0b7)
* Administrators curate an MCP Catalog of local servers that users enable with their own values – [a4be94a](https://github.com/yhagus/edgerunner/commit/a4be94a10444a50b6fe8493d0d168485b9b98892), [c06a5fb](https://github.com/yhagus/edgerunner/commit/c06a5fb6395eb77419e866846550bbab0efc8115), [a5b2938](https://github.com/yhagus/edgerunner/commit/a5b293886fd7c279ce41ca547f628496bb9c7672), [b9d0430](https://github.com/yhagus/edgerunner/commit/b9d04301b59e7ab1e655b1296193397043586eb1)

**Test Runs and Test Artifacts**
* Run browser or API Test Specs against a Target Environment without the agent, with live progress. Review HTML and JSON reports, traces, videos, screenshots and logs in the dashboard – [2c80157](https://github.com/yhagus/edgerunner/commit/2c80157d03719985d1d09123698c0374d4d1ddbd), [daf17e2](https://github.com/yhagus/edgerunner/commit/daf17e2619e5d0341be559e862c13255a38945f2), [2d40190](https://github.com/yhagus/edgerunner/commit/2d401907fcb3fa7e3bc18851b6bc8dba1ddfb123), [ab8f5f2](https://github.com/yhagus/edgerunner/commit/ab8f5f2db9f97c60432376340ce7bac65dfd2852), [8f4afdb](https://github.com/yhagus/edgerunner/commit/8f4afdb1152e8ea68d73d8c70ab4eb0a0d3f073a)
* Test Artifacts are kept on disk or in S3-compatible storage and deleted after 30 days by default (`ARTIFACT_RETENTION_DAYS`) – [89cec4b](https://github.com/yhagus/edgerunner/commit/89cec4bc900ca224182a832b24e01df1c2167522), [57042b4](https://github.com/yhagus/edgerunner/commit/57042b479b3cbdc0021c377ce77493eb3669a786)
* Launch a run again with the same branch overrides. Cancelling a run that keeps changing answers 503, a video that cannot play stops renewing its link, and Playwright's last-run note is not stored – [ef216b4](https://github.com/yhagus/edgerunner/commit/ef216b41f506dab6bb135628dca61d5304c3d795), [0e6f5ca](https://github.com/yhagus/edgerunner/commit/0e6f5ca802ff3bfc15f053d13f26fba04aef3762), [a761a16](https://github.com/yhagus/edgerunner/commit/a761a160cc9bfe066005c75e0cbc269d298b7755), [8065bb0](https://github.com/yhagus/edgerunner/commit/8065bb0c037b072e24d25f295dd36af812c2defa)

**Live preview and Interactive Takeover**
* Watch a browser Test Run live, or the agent's browser beside the conversation, with optional slow motion. Viewers only watch – [8bc046b](https://github.com/yhagus/edgerunner/commit/8bc046b06a7ccf4611757c741b1ffc7444e0b473), [710f5d0](https://github.com/yhagus/edgerunner/commit/710f5d0c92f88d86153afad5073cba7cbd73d4b4), [916f298](https://github.com/yhagus/edgerunner/commit/916f298bf360a9f11c74520d13c20435f01c7182), [0638c26](https://github.com/yhagus/edgerunner/commit/0638c2654bc5c1aa6e7e09fd82a4d92c194ff95b), [f80734f](https://github.com/yhagus/edgerunner/commit/f80734f91d22b2d56107207e7b68aff9c50333c4), [3f7f1c5](https://github.com/yhagus/edgerunner/commit/3f7f1c50c5828a9098cd1f24711d6bc5e6345c2d), [fc2638e](https://github.com/yhagus/edgerunner/commit/fc2638e27450ddfe2d5e20b9e98399b503c4a66f), [2c3f7a8](https://github.com/yhagus/edgerunner/commit/2c3f7a8dd1c498f98332930325816223e39525f5), [3e2ec51](https://github.com/yhagus/edgerunner/commit/3e2ec516ec186ba20fbd63b264a8223474aaa618), [c0a1bd7](https://github.com/yhagus/edgerunner/commit/c0a1bd70f13544e4712b7e1984b0bad2542de329)
* The agent explores your deployment in a real browser. The session is recorded as a Test Run with its transcript, and an unused browser closes after the idle timeout – [be16d26](https://github.com/yhagus/edgerunner/commit/be16d26c5c02b6ee130e62ba779ea27e4f8c15fa), [6826296](https://github.com/yhagus/edgerunner/commit/6826296834918c8acfe53da4a35a0679738bc4a2), [fdc8911](https://github.com/yhagus/edgerunner/commit/fdc8911d45c225d969dc4a5522f2374346281a7b), [9d7f5b1](https://github.com/yhagus/edgerunner/commit/9d7f5b147642ca3af565a226d7e954b14a27df28), [d481b1f](https://github.com/yhagus/edgerunner/commit/d481b1ff8dd96572fb804392a3b78889b6474c6f)
* Pause a live browser test or exploration, take control for SSO, a one-time code or a CAPTCHA, and hand it back. One person holds control at a time, the chat shows who, and leaving the page asks first – [ef9fd44](https://github.com/yhagus/edgerunner/commit/ef9fd442ea94d2620a9eb5a93ce339db009e3e23), [390ad20](https://github.com/yhagus/edgerunner/commit/390ad206395ebcef381c8e89a32a5aa2be5b3df8), [f4b64e7](https://github.com/yhagus/edgerunner/commit/f4b64e7987bf15d3ac57bfd3b10adac95fe47bf2), [530b8fc](https://github.com/yhagus/edgerunner/commit/530b8fc57c8829c4e2b8c1e8bf6aa54ddd1c5e38), [81b29a4](https://github.com/yhagus/edgerunner/commit/81b29a4b8050793907f928539f438cb0bf5f838a), [3478dab](https://github.com/yhagus/edgerunner/commit/3478dab827075bf86c3409770410504b14e43e7a), [00f8459](https://github.com/yhagus/edgerunner/commit/00f845997533ebcfc08e5c971bbdc8440ab11b57), [81ba638](https://github.com/yhagus/edgerunner/commit/81ba63858593b6af296d1e5dc3dfa2e197b57824)
* During takeover, typing works across keyboard layouts and scripts, file dialogs and `file:` addresses outside the QA Assets are blocked, the Playwright Inspector stays out of the way, and endless responses or a killed browser do not hang control – [4cc5ddc](https://github.com/yhagus/edgerunner/commit/4cc5ddca507b76345cd28fbf5b89c2515d231885), [1e77978](https://github.com/yhagus/edgerunner/commit/1e7797898d283ec4d7bc97a6bb3c2b9524786b85), [c417156](https://github.com/yhagus/edgerunner/commit/c417156b99aec912afad658fe5089e29f4f57cf6), [6290585](https://github.com/yhagus/edgerunner/commit/6290585cc72361a22667231e2f949935cf46b394), [448d3ff](https://github.com/yhagus/edgerunner/commit/448d3ffc5746ddfa956f119fa30ce1f7f3468934), [8266536](https://github.com/yhagus/edgerunner/commit/8266536aef6562cee31e91340e0cd06fe4ee1454), [2b08714](https://github.com/yhagus/edgerunner/commit/2b0871449308bd64a741554110bf33d4b6b32fe1)
* Save the signed-in session as an encrypted Browser Auth State and start later runs and presets with it – [a65e289](https://github.com/yhagus/edgerunner/commit/a65e28972639392814fbc81569c0050b615cec92), [6877883](https://github.com/yhagus/edgerunner/commit/68778830c5fd1591d8f33e72c25d1ad4a3a85fd6), [ae9bbcb](https://github.com/yhagus/edgerunner/commit/ae9bbcbe6ba8b75998a81d14597ac46c7caaadb1), [40c981d](https://github.com/yhagus/edgerunner/commit/40c981d48b0fb1c38f57d2a162ec44482e2d7260)

**Run Presets and Scheduled Runs**
* Save a test selection as a Run Preset and run it on a cron schedule in your time zone, with a preview of the next times – [4eb8838](https://github.com/yhagus/edgerunner/commit/4eb8838152d65aded689dfb31c16ef1453102099), [636fee1](https://github.com/yhagus/edgerunner/commit/636fee11e7d9b939908029fa31d51e44e26564ae), [c94bee5](https://github.com/yhagus/edgerunner/commit/c94bee5fa009113ff92c33ea900835512d442d68), [ae0daa3](https://github.com/yhagus/edgerunner/commit/ae0daa35c53fdc5054090bb05c59c9bfc0a9ca52), [eeac41f](https://github.com/yhagus/edgerunner/commit/eeac41f2651c9bb013e29d643180809c04316e9a)
* Send failed runs, and due times that got no run, to a webhook such as Slack or Discord – [cba818d](https://github.com/yhagus/edgerunner/commit/cba818d9d50c192ebfb63cb096e355059a487437), [7c9db5c](https://github.com/yhagus/edgerunner/commit/7c9db5c849bd3f47f175e2c28ac2bb2fe7577ac1), [25647b0](https://github.com/yhagus/edgerunner/commit/25647b043e768d5b0c4045d4a428984e74729624)

**QA Findings**
* Record a defect linked to its Test Run, screenshots and the pinned lines of code, let the agent draft one, and export it as Markdown for your issue tracker – [6d54dbb](https://github.com/yhagus/edgerunner/commit/6d54dbb1dc7ba08e262e5c8dab3f35034c1a4edb), [e994f7f](https://github.com/yhagus/edgerunner/commit/e994f7f2ed9fcbbc52072d0399f960a5d6260634), [36235bb](https://github.com/yhagus/edgerunner/commit/36235bbb808eb059bd4ffb817bceab76ae6a6d4b)

**Secret redaction**
* Environment Secrets, tokens and what a person types during takeover are replaced by `[REDACTED]` in results, events and stored files. When a session cannot be read, only screenshots and videos of the run are kept. Redaction does not cover everything: read [what still shows a secret](https://github.com/yhagus/edgerunner/blob/v0.1.0/docs/README.md#environment-secrets-in-results) – [f823757](https://github.com/yhagus/edgerunner/commit/f8237578eb1d623939a1fd98d54db1d292e33037), [5868f83](https://github.com/yhagus/edgerunner/commit/5868f83bbf0349901e56b6543fc5c8106d26e768), [5cb8114](https://github.com/yhagus/edgerunner/commit/5cb8114f77d2807350d1090ee7666490b2666a52), [aa5b736](https://github.com/yhagus/edgerunner/commit/aa5b736d7453f3524dfa23bc226ec713d8c35981), [918ee61](https://github.com/yhagus/edgerunner/commit/918ee615067c8ca6364304898e496d1b0e24cf9d), [14cde72](https://github.com/yhagus/edgerunner/commit/14cde7219cdb2b33a5b593256c7836b5a0ab29c9)

**Users, roles and sign-in**
* Sign in with email and password, review and revoke your login sessions, and manage users and roles. Password reset, password change and email verification are available through the API; the dashboard has no screens for them yet – [4e734a5](https://github.com/yhagus/edgerunner/commit/4e734a536d73d731f6065232c61027d5f49b3760), [1c92588](https://github.com/yhagus/edgerunner/commit/1c92588e3e6874be2696ce4e972dd7716dfaa176)
* Three seeded roles: `admin`, `qa_engineer` and the read-only `viewer`. An older `user` role becomes `viewer` when the database is migrated – [391a8e3](https://github.com/yhagus/edgerunner/commit/391a8e30fb3f097221e11fd852c7daf91834e4e2), [99e1cd6](https://github.com/yhagus/edgerunner/commit/99e1cd6f56d3f7cd2b671cab00e04a1d8f2dbec0), [4b25fdc](https://github.com/yhagus/edgerunner/commit/4b25fdc42d2dc44d7c03cc945a94195aedd6923d), [b4952bf](https://github.com/yhagus/edgerunner/commit/b4952bf3bf7ee93ec8027ba88dc6c010601d441f)
* Self-registration is off unless you set `SELF_REGISTRATION_ENABLED=true`, and deactivating an account signs it out everywhere – [57d772f](https://github.com/yhagus/edgerunner/commit/57d772f4a11793c8036e4f189dd0ae87d74e5eab), [41d3b85](https://github.com/yhagus/edgerunner/commit/41d3b85902263b537f88f114c7b114025c2854c0)

**Runners, limits and usage**
* Agent turns and Test Runs happen in short-lived, isolated containers with read-only snapshots of your code, on amd64 and arm64 – [14192f1](https://github.com/yhagus/edgerunner/commit/14192f1acaadb0335665301d6573f3572a1f565e), [d9b2e79](https://github.com/yhagus/edgerunner/commit/d9b2e79466fc61eb8ab4a2c81cc73f610105c149), [cfb281c](https://github.com/yhagus/edgerunner/commit/cfb281c65620bb805c2e5ed4df9bbee200bc6b93)
* Administrators limit concurrent runners, timeouts, turns and cost per prompt. Queued work shows that it is waiting, and token and cost usage is reported by Project, user and Chat Thread, including cancelled turns – [0e8b490](https://github.com/yhagus/edgerunner/commit/0e8b490550ba4d14e7a86c05301f4f5226688fa4), [b83abf5](https://github.com/yhagus/edgerunner/commit/b83abf50030d23c676c0c21f13aac2e2fa929ddc), [5024fd8](https://github.com/yhagus/edgerunner/commit/5024fd84634ccc2512114f436463df410722e744), [5c5cefb](https://github.com/yhagus/edgerunner/commit/5c5cefbcf33c81ea31d5ebff863fbf8be4bd3d17)
* Configure storage, runners, artifacts and secrets through environment variables, including `REDIS_DB` and `DOCKER_HOST`; the server warns at startup when Docker or the runner image is missing – [755c1cd](https://github.com/yhagus/edgerunner/commit/755c1cd1dabf990d1bd1fcad30219dcccd06be59), [3a1becf](https://github.com/yhagus/edgerunner/commit/3a1becf94e34ce2d6592a80f83ad8a63b5dcb36d), [8aaea56](https://github.com/yhagus/edgerunner/commit/8aaea56f9dd321c9a28ec9fcd5da7a6cc060a25c)

**Dashboard**
* The product is named Edgerunner, with its logo on the sign-in screen, the sidebar and the browser tab. Projects use a sidebar with a docked explorer – [bc119b4](https://github.com/yhagus/edgerunner/commit/bc119b475f5ab55f21cdc36947af1659885f57d4), [6ee022b](https://github.com/yhagus/edgerunner/commit/6ee022b45864e8f9e6ca6b40e0ce27fb1d4e3a37), [f64ade7](https://github.com/yhagus/edgerunner/commit/f64ade7dd1aeb90152a0567673d9517f3f4d16e5), [9079f69](https://github.com/yhagus/edgerunner/commit/9079f69df7795b91d16e2d8002db94f3b4f068ba)
* Forms, filters and narrow screens behave: API errors and layout hold up, quick filter changes and typed search letters are not lost, and notifications stay clear of panel buttons – [8aeead9](https://github.com/yhagus/edgerunner/commit/8aeead994152ba9464681e6219cb30057266579e), [90cb8a1](https://github.com/yhagus/edgerunner/commit/90cb8a16602b9737c777dd226255d678119b6475), [276dd1b](https://github.com/yhagus/edgerunner/commit/276dd1b7aa18773cad12672912849c90b01d854a), [8c62203](https://github.com/yhagus/edgerunner/commit/8c6220389225d21686d8589de570cdc996461201)

**API and integrators**
* The API is served over HTTP (port 8000) and gRPC (port 9000), with Swagger UI at `/docs` outside production. Users are described as `{id, name}`, and the fields `targetEnvironmentId` and `branchOverrides` are named the same everywhere – [ed19e27](https://github.com/yhagus/edgerunner/commit/ed19e274e02ec4df87137d6351380b1e8481310f), [8ca1e2f](https://github.com/yhagus/edgerunner/commit/8ca1e2f0ba3c5bc92c488cffff6bf4eda6d82cd5), [70b875f](https://github.com/yhagus/edgerunner/commit/70b875f183488642fc5f00eaa761b8a6e3db3d07)
* Request bodies are limited to 4 MiB, IDs are accepted in upper case, and the specification types nullable fields and shared request bodies correctly – [7d6debe](https://github.com/yhagus/edgerunner/commit/7d6debe16e8deb0a096172393decb8495cb4d72c), [da453c4](https://github.com/yhagus/edgerunner/commit/da453c4469aa64f340d0a25af3c057e85308deb7), [abf4196](https://github.com/yhagus/edgerunner/commit/abf419637b5b4be4950534f6e7eaecbe14a1c410), [e2301ea](https://github.com/yhagus/edgerunner/commit/e2301eadfc6db7df1f462ee41d65eceb4dee1c55), [5fd1847](https://github.com/yhagus/edgerunner/commit/5fd1847658a8ad38a46c0d40febb01b6f0b4c47b)

**Other improvements**
* Database indexes on references to users, environments and profiles – [61ffe9c](https://github.com/yhagus/edgerunner/commit/61ffe9c2f6513f0ec2f90657a298b92f272a9c73)

#### Features
* `assets`
  * [743f2c5](https://github.com/yhagus/edgerunner/commit/743f2c58872ac534dc855823e8bc56f473f7b313) feat(assets): browse qa assets and their history
  * [b9921c9](https://github.com/yhagus/edgerunner/commit/b9921c9b0dea97bf8d3b04b326070385f22bb5f2) feat(assets): revert commits and read their attribution
  * [e6471b4](https://github.com/yhagus/edgerunner/commit/e6471b4d0510e4f633ca909fe46410dbe5f15d11) feat(assets): commit what an agent turn changed
  * [bd385e4](https://github.com/yhagus/edgerunner/commit/bd385e47ad39e54477eb49ed96bf9c60aca1cd34) feat(assets): start projects with a runnable qa asset structure
  * [0b7509b](https://github.com/yhagus/edgerunner/commit/0b7509b0576ce9348c7fbd3620329b9c4824befb) feat(assets): commit dashboard edits of qa assets
* `auth`
  * [57d772f](https://github.com/yhagus/edgerunner/commit/57d772f4a11793c8036e4f189dd0ae87d74e5eab) feat(auth): disable self-registration unless configured
* `chat`
  * [3478dab](https://github.com/yhagus/edgerunner/commit/3478dab827075bf86c3409770410504b14e43e7a) feat(chat): tell a thread who has control of the agent's browser
* `conf`
  * [755c1cd](https://github.com/yhagus/edgerunner/commit/755c1cd1dabf990d1bd1fcad30219dcccd06be59) feat(conf): add storage, runner, artifact and secrets settings
  * [3a1becf](https://github.com/yhagus/edgerunner/commit/3a1becf94e34ce2d6592a80f83ad8a63b5dcb36d) feat(conf): select the logical redis database with REDIS_DB
* `environments`
  * [3c0c8be](https://github.com/yhagus/edgerunner/commit/3c0c8be9da55b42c9f7d52f0af160d094914ad24) feat(environments): store write-only environment secrets
  * [daa57fa](https://github.com/yhagus/edgerunner/commit/daa57fa24f7fa622e4afb1e97c2c920231d35c99) feat(environments): resolve an environment to pinned commits
  * [835bff1](https://github.com/yhagus/edgerunner/commit/835bff1b83cacb1403e2f9ec43d013409200bc92) feat(environments): map target environments to repository branches
  * [81fd638](https://github.com/yhagus/edgerunner/commit/81fd6384fe417df08d7020c3bf8d540db51907a5) feat(environments): add target environments per project
* `general`
  * [a65e289](https://github.com/yhagus/edgerunner/commit/a65e28972639392814fbc81569c0050b615cec92) feat: start the runs of a preset signed in
  * [f4b64e7](https://github.com/yhagus/edgerunner/commit/f4b64e7987bf15d3ac57bfd3b10adac95fe47bf2) feat: control a live browser through its preview
  * [530b8fc](https://github.com/yhagus/edgerunner/commit/530b8fc57c8829c4e2b8c1e8bf6aa54ddd1c5e38) feat: take over live browsers and save their sessions (wip)
  * [c94bee5](https://github.com/yhagus/edgerunner/commit/c94bee5fa009113ff92c33ea900835512d442d68) feat: launch Run Presets on cron schedules and report failures
  * [ef9fd44](https://github.com/yhagus/edgerunner/commit/ef9fd442ea94d2620a9eb5a93ce339db009e3e23) feat: lock control of a live browser across processes
  * [636fee1](https://github.com/yhagus/edgerunner/commit/636fee11e7d9b939908029fa31d51e44e26564ae) feat: compute due times of cron schedules in a time zone
  * [4eb8838](https://github.com/yhagus/edgerunner/commit/4eb8838152d65aded689dfb31c16ef1453102099) feat: save Test Run configurations as Run Presets
  * [0983e3d](https://github.com/yhagus/edgerunner/commit/0983e3d8ae31bde2f13e501e2b5c5e6710022e5e) feat: list Scenarios, Test Specs and test tags of a Project
  * [5335286](https://github.com/yhagus/edgerunner/commit/5335286f403561834b369899d8f8c3efc0420d5d) feat: read the cases of Scenarios and the tags of Test Specs
  * [6d54dbb](https://github.com/yhagus/edgerunner/commit/6d54dbb1dc7ba08e262e5c8dab3f35034c1a4edb) feat: manage QA Findings with pinned code and Markdown export
  * [2c80157](https://github.com/yhagus/edgerunner/commit/2c80157d03719985d1d09123698c0374d4d1ddbd) feat: run Test Specs without an agent and keep their artifacts
  * [cf892e9](https://github.com/yhagus/edgerunner/commit/cf892e9dbc734e874be1849c287d53050c8d2b91) feat: serve chat threads with live events
  * [22b7ef3](https://github.com/yhagus/edgerunner/commit/22b7ef3f213b99e484cff0ee89377fe9e77e62dc) feat: run chat turns in a worker and keep what they showed
  * [a11c81f](https://github.com/yhagus/edgerunner/commit/a11c81f7adcc916ee62e6afef9709a530e4b33ea) feat: define chat threads and turns
  * [89bf365](https://github.com/yhagus/edgerunner/commit/89bf36542a47a600b2bd63e6f8dd15ea323cad18) feat: add exclusive leases with stop requests
  * [22f1bb0](https://github.com/yhagus/edgerunner/commit/22f1bb0103f2540ce3b0a3b4a4e28aa441ce6afd) feat: add live event streams over Redis and SSE
  * [48cc70c](https://github.com/yhagus/edgerunner/commit/48cc70c5e514c43dc71a0d43f2bc9ec96befcfd6) feat: add the repository explorer api
  * [467029f](https://github.com/yhagus/edgerunner/commit/467029f6ce3d9a93c45c4d617af3d5d6f2923e33) feat: read mirrors safely while a sync replaces them
  * [36b036e](https://github.com/yhagus/edgerunner/commit/36b036e1220270408980548eb1a2b16d9ba2f7e0) feat: diff commits and refs of git repositories
  * [4b35fed](https://github.com/yhagus/edgerunner/commit/4b35fedcc8e970d8177e04d2df5cb69cecb80166) feat: read directories and files of git repositories
  * [9949480](https://github.com/yhagus/edgerunner/commit/9949480cbe3c1766d6431f7ac9da428588c410d1) feat: read refs and commit history of git repositories
  * [17d7554](https://github.com/yhagus/edgerunner/commit/17d75545b68303ac90bd591243ee32a6d45d4d23) feat: bind git access tokens to one host
  * [984700f](https://github.com/yhagus/edgerunner/commit/984700f4b694cce1e743f21a75379b5285067b7d) feat: add projects, git credentials and tracked repository mirrors
  * [cde23be](https://github.com/yhagus/edgerunner/commit/cde23be98046ac657ae4edf15f4e0b629e69b582) feat: resolve agent profiles for a turn and audit their changes
  * [c06a5fb](https://github.com/yhagus/edgerunner/commit/c06a5fb6395eb77419e866846550bbab0efc8115) feat: let users enable mcp catalog entries with their own values
  * [df4ecc3](https://github.com/yhagus/edgerunner/commit/df4ecc3cd1fff8260d2c2cf65c21578826bed3ab) feat: add remote mcp servers to agent profiles
  * [57042b4](https://github.com/yhagus/edgerunner/commit/57042b479b3cbdc0021c377ce77493eb3669a786) feat: delete expired artifacts with a periodic job
  * [89cec4b](https://github.com/yhagus/edgerunner/commit/89cec4bc900ca224182a832b24e01df1c2167522) feat: store and serve test artifacts outside the request timeout
  * [0b09d32](https://github.com/yhagus/edgerunner/commit/0b09d324b5e2a2533279607dd7aaa0975a02f6b4) feat: add agent profile instructions and skills api
  * [a4be94a](https://github.com/yhagus/edgerunner/commit/a4be94a10444a50b6fe8493d0d168485b9b98892) feat: add the admin-curated mcp catalog api
  * [1c92588](https://github.com/yhagus/edgerunner/commit/1c92588e3e6874be2696ce4e972dd7716dfaa176) feat: scaffold web dashboard with sign-in, users and roles
  * [10c1925](https://github.com/yhagus/edgerunner/commit/10c1925b37d96c84e5e976a1ca9f172efbbbf730) feat: resolve, rotate and audit auth profiles
  * [7420c31](https://github.com/yhagus/edgerunner/commit/7420c3195669510ccf9e1ff64bb684e483a54490) feat: validate auth profile endpoints
  * [c838562](https://github.com/yhagus/edgerunner/commit/c838562c1e32a78fa0e3e8b6bb94c76be24a090f) feat: add shared and personal auth profile services
* `preview`
  * [fdc8911](https://github.com/yhagus/edgerunner/commit/fdc8911d45c225d969dc4a5522f2374346281a7b) feat(preview): prove live previews and exploring on real browsers
  * [be16d26](https://github.com/yhagus/edgerunner/commit/be16d26c5c02b6ee130e62ba779ea27e4f8c15fa) feat(preview): let the agent explore a browser that users watch live
  * [916f298](https://github.com/yhagus/edgerunner/commit/916f298bf360a9f11c74520d13c20435f01c7182) feat(preview): stream live test runs to noVNC through an authenticated websocket
  * [710f5d0](https://github.com/yhagus/edgerunner/commit/710f5d0c92f88d86153afad5073cba7cbd73d4b4) feat(preview): carry screens between processes through redis
  * [0638c26](https://github.com/yhagus/edgerunner/commit/0638c2654bc5c1aa6e7e09fd82a4d92c194ff95b) feat(preview): let viewers of a screen watch only
* `rbac`
  * [99e1cd6](https://github.com/yhagus/edgerunner/commit/99e1cd6f56d3f7cd2b671cab00e04a1d8f2dbec0) feat(rbac): turn the deployed user role into viewer
  * [391a8e3](https://github.com/yhagus/edgerunner/commit/391a8e30fb3f097221e11fd852c7daf91834e4e2) feat(rbac): seed admin, qa_engineer and viewer with the full catalog
* `redact`
  * [5cb8114](https://github.com/yhagus/edgerunner/commit/5cb8114f77d2807350d1090ee7666490b2666a52) feat(redact): hide secrets of any length from a model
  * [5868f83](https://github.com/yhagus/edgerunner/commit/5868f83bbf0349901e56b6543fc5c8106d26e768) feat(redact): add secrets to a redactor in use
  * [f823757](https://github.com/yhagus/edgerunner/commit/f8237578eb1d623939a1fd98d54db1d292e33037) feat(redact): hide secrets in texts, traces and reports
* `rfb`
  * [390ad20](https://github.com/yhagus/edgerunner/commit/390ad206395ebcef381c8e89a32a5aa2be5b3df8) feat(rfb): release held input and remember typed text
* `runner`
  * [8aaea56](https://github.com/yhagus/edgerunner/commit/8aaea56f9dd321c9a28ec9fcd5da7a6cc060a25c) feat(runner): read DOCKER_HOST from .env and check Docker at startup
  * [6826296](https://github.com/yhagus/edgerunner/commit/6826296834918c8acfe53da4a35a0679738bc4a2) feat(runner): let an agent drive the browser of an exploratory run
  * [8bc046b](https://github.com/yhagus/edgerunner/commit/8bc046b06a7ccf4611757c741b1ffc7444e0b473) feat(runner): show live runs on a screen that viewers can connect to
  * [0e8b490](https://github.com/yhagus/edgerunner/commit/0e8b490550ba4d14e7a86c05301f4f5226688fa4) feat(runner): enforce admin guardrails and report usage
  * [daf17e2](https://github.com/yhagus/edgerunner/commit/daf17e2619e5d0341be559e862c13255a38945f2) feat(runner): write the reports and recordings that Test Runs store
  * [cea79a1](https://github.com/yhagus/edgerunner/commit/cea79a11c553fe2f122d253103320d33a7e91225) feat(runner): tell the agent how to cite code by folder and lines
  * [de3a819](https://github.com/yhagus/edgerunner/commit/de3a819dd6a6d2108d77d850a9ad7e8fb5e328bf) feat(runner): limit runner egress and document runner hosts
  * [91fbe7b](https://github.com/yhagus/edgerunner/commit/91fbe7b5f1a1f666b2eace07afeff0b7a369b8d0) feat(runner): add runner image, daemon and Docker launcher
  * [cfb281c](https://github.com/yhagus/edgerunner/commit/cfb281c65620bb805c2e5ed4df9bbee200bc6b93) feat(runner): select docker or fake runners by configuration
  * [f719c19](https://github.com/yhagus/edgerunner/commit/f719c193120edadcacd697dd528235db8bf11305) feat(runner): give the agent git history and secret names as tools
  * [d9b2e79](https://github.com/yhagus/edgerunner/commit/d9b2e79466fc61eb8ab4a2c81cc73f610105c149) feat(runner): run agent turns and playwright through a daemon
  * [14192f1](https://github.com/yhagus/edgerunner/commit/14192f1acaadb0335665301d6573f3572a1f565e) feat(runner): define the executor seam and the daemon protocol
* `schedules`
  * [cba818d](https://github.com/yhagus/edgerunner/commit/cba818d9d50c192ebfb63cb096e355059a487437) feat(schedules): report due times that got no test run
* `secrets`
  * [6b2199c](https://github.com/yhagus/edgerunner/commit/6b2199cc8d0709c498b1fa4b9c47a5dc652642a7) feat(secrets): add a row-bound AES-256-GCM cipher
* `users`
  * [41d3b85](https://github.com/yhagus/edgerunner/commit/41d3b85902263b537f88f114c7b114025c2854c0) feat(users): deactivate accounts and revoke their login sessions
* `web`
  * [6ee022b](https://github.com/yhagus/edgerunner/commit/6ee022b45864e8f9e6ca6b40e0ce27fb1d4e3a37) feat(web): add Edgerunner logo and SVG favicon
  * [f64ade7](https://github.com/yhagus/edgerunner/commit/f64ade7dd1aeb90152a0567673d9517f3f4d16e5) feat(web): replace the project tabs with a sidebar and docked explorer
  * [9d7f5b1](https://github.com/yhagus/edgerunner/commit/9d7f5b147642ca3af565a226d7e954b14a27df28) feat(web): name the agent transcript of an exploration
  * [0e7fd3d](https://github.com/yhagus/edgerunner/commit/0e7fd3de50534149a531caf34141cab1b73b1050) feat(web): browse, filter and run Test Specs by kind and tag
  * [6877883](https://github.com/yhagus/edgerunner/commit/68778830c5fd1591d8f33e72c25d1ad4a3a85fd6) feat(web): start test runs and presets with a browser auth state
  * [81b29a4](https://github.com/yhagus/edgerunner/commit/81b29a4b8050793907f928539f438cb0bf5f838a) feat(web): take control of a live browser and save its session
  * [f030f65](https://github.com/yhagus/edgerunner/commit/f030f65e529f63d50afa0417e20bc716ed8e2714) feat(web): browse scenarios with their cases, tags and test specs
  * [eeac41f](https://github.com/yhagus/edgerunner/commit/eeac41f2651c9bb013e29d643180809c04316e9a) feat(web): manage run presets and scheduled runs
  * [ae0daa3](https://github.com/yhagus/edgerunner/commit/ae0daa35c53fdc5054090bb05c59c9bfc0a9ca52) feat(web): preview when a cron schedule is due
  * [3f7f1c5](https://github.com/yhagus/edgerunner/commit/3f7f1c50c5828a9098cd1f24711d6bc5e6345c2d) feat(web): show the browser of the agent beside the conversation
  * [fc2638e](https://github.com/yhagus/edgerunner/commit/fc2638e27450ddfe2d5e20b9e98399b503c4a66f) feat(web): offer slow motion for test runs and chat turns
  * [f80734f](https://github.com/yhagus/edgerunner/commit/f80734f91d22b2d56107207e7b68aff9c50333c4) feat(web): show the live browser of a test run
  * [b83abf5](https://github.com/yhagus/edgerunner/commit/b83abf50030d23c676c0c21f13aac2e2fa929ddc) feat(web): add runner limits, usage and waiting for a runner
  * [e994f7f](https://github.com/yhagus/edgerunner/commit/e994f7f2ed9fcbbc52072d0399f960a5d6260634) feat(web): manage QA Findings with code, evidence and Markdown export
  * [2d40190](https://github.com/yhagus/edgerunner/commit/2d401907fcb3fa7e3bc18851b6bc8dba1ddfb123) feat(web): add test runs with live progress and artifact viewers
  * [ab8f5f2](https://github.com/yhagus/edgerunner/commit/ab8f5f2db9f97c60432376340ce7bac65dfd2852) feat(web): host the playwright trace viewer behind a strict policy
  * [560875b](https://github.com/yhagus/edgerunner/commit/560875b8c3ad8b77813a7241fc01a7229a668232) feat(web): add the chat workspace of a project
  * [7c8175a](https://github.com/yhagus/edgerunner/commit/7c8175a81f1cbb77aa320923a4392d295c75dd01) feat(web): render agent markdown safely and follow live events
  * [868f0ae](https://github.com/yhagus/edgerunner/commit/868f0ae6d77d36112a1f36b486c0fbb8f3f5ad4b) feat(web): add QA Assets screens
  * [484ed3b](https://github.com/yhagus/edgerunner/commit/484ed3bf29fe25a9b96db2546be9c25491b648fc) feat(web): show commits, diffs and comparisons in the explorer
  * [e8efa56](https://github.com/yhagus/edgerunner/commit/e8efa562d745c1b0c45c7c32d76e304d40895f92) feat(web): fit the target environments on narrow screens
  * [7371951](https://github.com/yhagus/edgerunner/commit/73719510263420dbc6b5b90b4854e01eaec665ee) feat(web): browse and read repository files in the explorer
  * [8bfa342](https://github.com/yhagus/edgerunner/commit/8bfa342d134f5f75893bced750ba91d57ebf4fa7) feat(web): add write-only environment secrets
  * [daacaba](https://github.com/yhagus/edgerunner/commit/daacaba0265bdf3b9ef52b93251c882e2a783277) feat(web): add branch mappings with a searchable branch picker
  * [9a4fcf5](https://github.com/yhagus/edgerunner/commit/9a4fcf5d77c83aee312fe42edf678022dc728a5b) feat(web): add deep links into the repository explorer
  * [262886b](https://github.com/yhagus/edgerunner/commit/262886bdbbcfa8ac9b7ef4d83b1dd88d851373d9) feat(web): add the target environments of a project
  * [9079f69](https://github.com/yhagus/edgerunner/commit/9079f69df7795b91d16e2d8002db94f3b4f068ba) feat(web): mark the sidebar entry of the open project
  * [4a70144](https://github.com/yhagus/edgerunner/commit/4a70144cb6ba78c24d88c011ecbf6d0f9aaae89b) feat(web): add git credentials screen
  * [9bad00e](https://github.com/yhagus/edgerunner/commit/9bad00e60563857a9548e465df427e210fdc928a) feat(web): register tracked repositories and follow their sync
  * [47576a1](https://github.com/yhagus/edgerunner/commit/47576a1434cbc203abed259f46d338c46d0f6103) feat(web): add project list and project shell
  * [b9d0430](https://github.com/yhagus/edgerunner/commit/b9d04301b59e7ab1e655b1296193397043586eb1) feat(web): add mcp catalog selections to the agent profile
  * [6986e52](https://github.com/yhagus/edgerunner/commit/6986e52db3d621f8320e736e8674e0ff02e4b0b7) feat(web): add agent profile instructions, skills and remote mcp
  * [012b4d5](https://github.com/yhagus/edgerunner/commit/012b4d594dcd245ba06b6a84137ecf66b5f73b79) feat(web): edit and delete auth profiles
  * [a5b2938](https://github.com/yhagus/edgerunner/commit/a5b293886fd7c279ce41ca547f628496bb9c7672) feat(web): add mcp catalog administration
  * [e9c8d7f](https://github.com/yhagus/edgerunner/commit/e9c8d7fbc8af5f9429691ea3f5b722f3e9a09379) feat(web): list and create auth profiles
* `workspace`
  * [a28e935](https://github.com/yhagus/edgerunner/commit/a28e9357171834edc697a239c2185d47fa3a703f) feat(workspace): share read-only repository snapshots between runs

#### Bug fixes
* `chat`
  * [89e3e64](https://github.com/yhagus/edgerunner/commit/89e3e64c7f3bac29b9f6d10de7f6e8abc89f5bb5) fix(chat): say when the conversation of a turn was not saved
  * [3413d4d](https://github.com/yhagus/edgerunner/commit/3413d4d5bf58266c236246229ff51bc938e3c68b) fix(chat): keep the waiting time in the events of a started turn
* `findings`
  * [36235bb](https://github.com/yhagus/edgerunner/commit/36235bbb808eb059bd4ffb817bceab76ae6a6d4b) fix(findings): name a branch only when it contains the commit
* `general`
  * [aa5b736](https://github.com/yhagus/edgerunner/commit/aa5b736d7453f3524dfa23bc226ec713d8c35981) fix: keep what a person types and their session from model and artifacts
  * [8f4afdb](https://github.com/yhagus/edgerunner/commit/8f4afdb1152e8ea68d73d8c70ab4eb0a0d3f073a) fix: prove test runs on real containers and report cut-off tests
  * [14cde72](https://github.com/yhagus/edgerunner/commit/14cde7219cdb2b33a5b593256c7836b5a0ab29c9) fix: keep whole secrets together when redacting a stream
  * [ae56bf3](https://github.com/yhagus/edgerunner/commit/ae56bf30fa62b8e85990d2d187b44ab61b35f7db) fix: list packs while a sync removes temporary files
  * [5fd1847](https://github.com/yhagus/edgerunner/commit/5fd1847658a8ad38a46c0d40febb01b6f0b4c47b) fix: generate types for request bodies that operations share
  * [8aeead9](https://github.com/yhagus/edgerunner/commit/8aeead994152ba9464681e6219cb30057266579e) fix: keep api errors, layout and registration working in the dashboard
* `git`
  * [385aee6](https://github.com/yhagus/edgerunner/commit/385aee63285f2ed4b8682fff602832c4ea7143df) fix(git): resolve branch overrides with one bounded lookup
* `migrations`
  * [4b25fdc](https://github.com/yhagus/edgerunner/commit/4b25fdc42d2dc44d7c03cc945a94195aedd6923d) fix(migrations): roll back the viewer role beside a custom user role
* `preview`
  * [3e2ec51](https://github.com/yhagus/edgerunner/commit/3e2ec516ec186ba20fbd63b264a8223474aaa618) fix(preview): stay starting until the browser window is there
  * [2c3f7a8](https://github.com/yhagus/edgerunner/commit/2c3f7a8dd1c498f98332930325816223e39525f5) fix(preview): let viewers read why a preview ends
* `roles`
  * [b4952bf](https://github.com/yhagus/edgerunner/commit/b4952bf3bf7ee93ec8027ba88dc6c010601d441f) fix(roles): accept the name of qa_engineer in role updates
* `runner`
  * [fff7218](https://github.com/yhagus/edgerunner/commit/fff72185302fd0e2df494e3a189cf1a0c5eb4fb3) fix(runner): refuse images without the latest session handling
  * [5c5cefb](https://github.com/yhagus/edgerunner/commit/5c5cefbcf33c81ea31d5ebff863fbf8be4bd3d17) fix(runner): count the tokens of cancelled and over-budget turns
* `server`
  * [da453c4](https://github.com/yhagus/edgerunner/commit/da453c4469aa64f340d0a25af3c057e85308deb7) fix(server): treat ids in upper case as the same records
  * [7d6debe](https://github.com/yhagus/edgerunner/commit/7d6debe16e8deb0a096172393decb8495cb4d72c) fix(server): limit request bodies to 4 MiB
* `takeover`
  * [2b08714](https://github.com/yhagus/edgerunner/commit/2b0871449308bd64a741554110bf33d4b6b32fe1) fix(takeover): notice a browser that is killed right after a claim
  * [918ee61](https://github.com/yhagus/edgerunner/commit/918ee615067c8ca6364304898e496d1b0e24cf9d) fix(takeover): store no texts of a run with an unknown session
  * [4cc5ddc](https://github.com/yhagus/edgerunner/commit/4cc5ddca507b76345cd28fbf5b89c2515d231885) fix(takeover): recognise what keyboards in other scripts type
  * [8266536](https://github.com/yhagus/edgerunner/commit/8266536aef6562cee31e91340e0cd06fe4ee1454) fix(takeover): do not wait for responses without an end
  * [448d3ff](https://github.com/yhagus/edgerunner/commit/448d3ffc5746ddfa956f119fa30ce1f7f3468934) fix(takeover): keep Playwright's Inspector away from the holder
  * [1e77978](https://github.com/yhagus/edgerunner/commit/1e7797898d283ec4d7bc97a6bb3c2b9524786b85) fix(takeover): keep a typed text together across AltGr and corrections
* `test-runs`
  * [8065bb0](https://github.com/yhagus/edgerunner/commit/8065bb0c037b072e24d25f295dd36af812c2defa) fix(test-runs): do not store Playwright's note about the last run
  * [0e6f5ca](https://github.com/yhagus/edgerunner/commit/0e6f5ca802ff3bfc15f053d13f26fba04aef3762) fix(test-runs): answer 503 when a run keeps changing during cancel
* `web`
  * [90cb8a1](https://github.com/yhagus/edgerunner/commit/90cb8a16602b9737c777dd226255d678119b6475) fix(web): keep quick filter changes from undoing each other
  * [7c9db5c](https://github.com/yhagus/edgerunner/commit/7c9db5c849bd3f47f175e2c28ac2bb2fe7577ac1) fix(web): show why a reported time had no Test Run
  * [25647b0](https://github.com/yhagus/edgerunner/commit/25647b043e768d5b0c4045d4a428984e74729624) fix(web): bear webhook reports and notices of kinds to come
  * [d481b1f](https://github.com/yhagus/edgerunner/commit/d481b1ff8dd96572fb804392a3b78889b6474c6f) fix(web): say that the idle timeout closes a browser
  * [40c981d](https://github.com/yhagus/edgerunner/commit/40c981d48b0fb1c38f57d2a162ec44482e2d7260) fix(web): use the words of the glossary for sessions and navigation
  * [f9bf296](https://github.com/yhagus/edgerunner/commit/f9bf296532e6b0268bdb5d5e455a068540c64cd3) fix(web): stop polling a left Chat Thread and announce only news
  * [909460a](https://github.com/yhagus/edgerunner/commit/909460a055b80158c8d2a9e28d8bdbdf16eb72ad) fix(web): keep a form or question open until its answer arrives
  * [276dd1b](https://github.com/yhagus/edgerunner/commit/276dd1b7aa18773cad12672912849c90b01d854a) fix(web): keep letters typed while a user search is under way
  * [ae9bbcb](https://github.com/yhagus/edgerunner/commit/ae9bbcbe6ba8b75998a81d14597ac46c7caaadb1) fix(web): show the Browser Auth States in full on a phone
  * [ef216b4](https://github.com/yhagus/edgerunner/commit/ef216b41f506dab6bb135628dca61d5304c3d795) fix(web): keep ref overrides when a Test Run is launched again
  * [00f8459](https://github.com/yhagus/edgerunner/commit/00f845997533ebcfc08e5c971bbdc8440ab11b57) fix(web): ask before leaving a browser under control and keep it hidden
  * [13fe371](https://github.com/yhagus/edgerunner/commit/13fe371ef88568fcd2cd051de72648e3a7d08686) fix(web): keep the tag filter when a Scenario is run
  * [81ba638](https://github.com/yhagus/edgerunner/commit/81ba63858593b6af296d1e5dc3dfa2e197b57824) fix(web): let go of a takeover that arrives after leaving the page
  * [4d281f7](https://github.com/yhagus/edgerunner/commit/4d281f731967aa9a0a0679308f16b6148bc8b1b6) fix(web): keep live answers and the reading place in a chat
  * [a761a16](https://github.com/yhagus/edgerunner/commit/a761a160cc9bfe066005c75e0cbc269d298b7755) fix(web): stop renewing the link of a video that cannot play
  * [abf4196](https://github.com/yhagus/edgerunner/commit/abf419637b5b4be4950534f6e7eaecbe14a1c410) fix(web): type nullable message fields of api responses
  * [e2301ea](https://github.com/yhagus/edgerunner/commit/e2301eadfc6db7df1f462ee41d65eceb4dee1c55) fix(web): type nullable message fields of api responses
  * [3864dbb](https://github.com/yhagus/edgerunner/commit/3864dbb9f5169b3aa7d7248e851ec6ccea7af928) fix(web): stop following syncs once the project is gone
  * [8c62203](https://github.com/yhagus/edgerunner/commit/8c6220389225d21686d8589de570cdc996461201) fix(web): keep toasts clear of slideover buttons
  * [88636a7](https://github.com/yhagus/edgerunner/commit/88636a7731b016fe2d15e771f2a595d7d3390a65) fix(web): keep auth profile titles readable on narrow screens

#### Performance
* `migrations`
  * [61ffe9c](https://github.com/yhagus/edgerunner/commit/61ffe9c2f6513f0ec2f90657a298b92f272a9c73) perf(migrations): index the references to users, environments and profiles

#### Refactors
* `api`
  * [ed19e27](https://github.com/yhagus/edgerunner/commit/ed19e274e02ec4df87137d6351380b1e8481310f) refactor(api)!: describe every user as {id, name} (**breaking**)
  * [70b875f](https://github.com/yhagus/edgerunner/commit/70b875f183488642fc5f00eaa761b8a6e3db3d07) refactor(api)!: use one branchOverrides with one check everywhere (**breaking**)
  * [8ca1e2f](https://github.com/yhagus/edgerunner/commit/8ca1e2f0ba3c5bc92c488cffff6bf4eda6d82cd5) refactor(api)!: call the environment target_environment_id everywhere (**breaking**)
* `chat`
  * [407751e](https://github.com/yhagus/edgerunner/commit/407751ec3952d639f76d04dcd22cb26d442f8e8c) refactor(chat): learn who has control from the chat's own events
* `data`
  * [1fac701](https://github.com/yhagus/edgerunner/commit/1fac701d77e0182ddd250682d6ab20d22436dc32) refactor(data): set the isolation of usage reports through gorm
* `general`
  * [bc119b4](https://github.com/yhagus/edgerunner/commit/bc119b475f5ab55f21cdc36947af1659885f57d4) refactor: rename qa-web-agent to edgerunner
  * [2afe585](https://github.com/yhagus/edgerunner/commit/2afe585c28242421b2fac44a0af73524d9927b71) refactor: share config, header and database helpers
  * [909f4b5](https://github.com/yhagus/edgerunner/commit/909f4b5a32cb58600bd67f9899ebbb345f3cf50b) refactor: share permission checks, audit events and small helpers
  * [1d84375](https://github.com/yhagus/edgerunner/commit/1d84375ae853ee50519a95545a03951ba0236326) refactor: name users with one UserRef
  * [8806aa0](https://github.com/yhagus/edgerunner/commit/8806aa02f3bb5216dab2f18978b62b4feb40be92) refactor: let callers outside biz wrap a secret
* `queues`
  * [31f7f51](https://github.com/yhagus/edgerunner/commit/31f7f51e8fd7b7b65e1410823893110d31977fa6) refactor(queues): run all id queues with one task worker
* `web`
  * [214416f](https://github.com/yhagus/edgerunner/commit/214416f5546166e423403cccda9e90c8710a346c) refactor(web): follow the names of the final API
  * [77b9068](https://github.com/yhagus/edgerunner/commit/77b90689fbe3510f90a4f0d27811af77683a96fe) refactor(web): drop a cast and nested ternaries
  * [ce079c0](https://github.com/yhagus/edgerunner/commit/ce079c039e65f1038d1d08c2e1f5844b70c6dd05) refactor(web): use the shared helpers instead of copies
  * [aa747b7](https://github.com/yhagus/edgerunner/commit/aa747b72550346c7869020ff8e0d42eb2283695e) refactor(web): read the query of an address in one place
  * [9a8ea1b](https://github.com/yhagus/edgerunner/commit/9a8ea1bf4219e7f531fb6785ae90034f51bc5aab) refactor(web): share the fields of secret headers
  * [21fe4d6](https://github.com/yhagus/edgerunner/commit/21fe4d695f47c273fa7bb7d6d30872fe7c5d6f2d) refactor(web): remove the unused duplicate of durationText
  * [91788d7](https://github.com/yhagus/edgerunner/commit/91788d7ce2ceaed2fc50ea7e109c73de2322aaa0) refactor(web): share editor, history and path parts between screens

#### Docs
* `api`
  * [18cce33](https://github.com/yhagus/edgerunner/commit/18cce33cb65210efc8bdbb911ce3bb4946f0d490) docs(api): regenerate the reason of omitted artifacts
* `general`
  * [64d280c](https://github.com/yhagus/edgerunner/commit/64d280c9c31b1d5c8235ca1f2e70f03068557d8e) docs: shorten the README and move the full guide to docs
  * [5ee3f03](https://github.com/yhagus/edgerunner/commit/5ee3f0323eec38692cc00ceda73714dadff6657b) docs: say what a run forgets and when a browser counts as idle
  * [ed678bc](https://github.com/yhagus/edgerunner/commit/ed678bc49c54fac15974aa9e318680e960ebf2c1) docs: describe takeovers and browser auth states
  * [31df525](https://github.com/yhagus/edgerunner/commit/31df52577d970530849c1e3b756eb295e2adb0d6) docs: say what records when the Project does not
  * [a114ca8](https://github.com/yhagus/edgerunner/commit/a114ca8e8ca7cf8f16ac6fd04ceb5318966684cd) docs: describe Scenarios, Run Presets, schedules and webhooks
  * [9cae37d](https://github.com/yhagus/edgerunner/commit/9cae37d65c3e299ef87b7cd041688524516e0128) docs: describe Test Runs and what redaction cannot hide
  * [5e399c0](https://github.com/yhagus/edgerunner/commit/5e399c06d3676e1fbb08bcb0aed5aa86d3cc5f7f) docs: describe chat threads and their events
  * [d269c4a](https://github.com/yhagus/edgerunner/commit/d269c4a3e16702d3ae7d8c97a27ae7c24af8cd47) docs: describe the qa asset repositories
  * [67d0ee6](https://github.com/yhagus/edgerunner/commit/67d0ee690e035d97793e20a9c281b47412d1209f) docs: describe target environments and environment secrets
  * [2c62b74](https://github.com/yhagus/edgerunner/commit/2c62b7486b796ad819eae634b8b168cce66f1e9e) docs: describe the web dashboard and add its make targets
  * [2232b87](https://github.com/yhagus/edgerunner/commit/2232b879a5e87e3181d07a829b3e7fa33d237a23) docs: describe artifacts, streaming routes and periodic jobs
  * [ecfbee3](https://github.com/yhagus/edgerunner/commit/ecfbee3bcaff42a2d49cc4758411d41ad8467706) docs: describe agent profiles and the mcp catalog
  * [f43a218](https://github.com/yhagus/edgerunner/commit/f43a218104c9baacb3a6c616d46428ad93dd4f3a) docs: explain how to run and extend the dashboard
  * [0699146](https://github.com/yhagus/edgerunner/commit/06991466df477c27d70464dd19c82c2d88486a25) docs: describe roles, provisioning and the platform settings
* `runner`
  * [cf63c02](https://github.com/yhagus/edgerunner/commit/cf63c02ff375f1b3446bed54a32bd1c97302f23f) docs(runner): say when a tool has to return
* `web`
  * [3ab3809](https://github.com/yhagus/edgerunner/commit/3ab380972561c9f7a99f282b6f90a1c07d0a0ec2) docs(web): describe QA Asset links and the code editor
  * [2a6c789](https://github.com/yhagus/edgerunner/commit/2a6c789cdff852721a51688e320c09c6738e9676) docs(web): describe project tabs and git test helpers

#### Tests
* `assets`
  * [01511a1](https://github.com/yhagus/edgerunner/commit/01511a1e6b6686d05f7c556c9da73551f575ff56) test(assets): cover attribution and concurrent turns
  * [00573d5](https://github.com/yhagus/edgerunner/commit/00573d504bd30649b625142d9b914c54c60db4c1) test(assets): cover paths and concurrent edits
* `contract`
  * [71652f3](https://github.com/yhagus/edgerunner/commit/71652f3a6c45c7029c69eb9cc5dd63ef1ffecb64) test(contract): judge whole pictures and wait for a held action
  * [75c2fde](https://github.com/yhagus/edgerunner/commit/75c2fded68e26de7c9c38685c922411257545a9f) test(contract): fail instead of waiting for a server that is stuck
  * [5e68430](https://github.com/yhagus/edgerunner/commit/5e68430e0f06765136e36d126fcac8ae5bf066af) test(contract): cancel a turn once its answer has arrived
  * [15aa78b](https://github.com/yhagus/edgerunner/commit/15aa78b2a25b84dcea3653759e1553d20cd68271) test(contract): wait for the whole page before comparing
  * [6290585](https://github.com/yhagus/edgerunner/commit/6290585cc72361a22667231e2f949935cf46b394) test(contract): pause at every place and keep the runner's files
  * [6b35ae1](https://github.com/yhagus/edgerunner/commit/6b35ae17dab6bd5b8c8f3ccae52c128d9082e963) test(contract): sign in by hand and reuse the session
* `general`
  * [b55491c](https://github.com/yhagus/edgerunner/commit/b55491c828a29df8443c08e3b6a8a7d4a0b2d93f) test: share one polling helper
  * [ef5c9b7](https://github.com/yhagus/edgerunner/commit/ef5c9b7ca37dad7c0d410c53d7262067c85976c4) test: wait for events instead of sleeping, and limit parsing time
  * [db368e9](https://github.com/yhagus/edgerunner/commit/db368e97714dd859abe8c2c5352564e84acaaff5) test: reproduce what a takeover leaks to the model and the artifacts
  * [c417156](https://github.com/yhagus/edgerunner/commit/c417156b99aec912afad658fe5089e29f4f57cf6) test: browser auth states and exploring with a person in control
  * [c76ea85](https://github.com/yhagus/edgerunner/commit/c76ea85d275a58a44a80c2ef18605b5bc82276fd) test: measure usage of a turn that takes time
  * [e84eb88](https://github.com/yhagus/edgerunner/commit/e84eb88bde9628c4b4fb3e24c548b1e742a767d3) test: cover QA Findings drafted by the agent and document them
  * [7530118](https://github.com/yhagus/edgerunner/commit/753011822a8ea0f838b5760c8a0090e34513d240) test: cover the artifact limits of a Test Run
  * [e8737e9](https://github.com/yhagus/edgerunner/commit/e8737e96ff93486eb25411890f661753c41b055c) test: cover how chat turns end, access and code pinning
  * [aabff91](https://github.com/yhagus/edgerunner/commit/aabff91c78ddfb808e1f528717a6cad85020e25d) test: bound how long live event tests wait
  * [9e68d62](https://github.com/yhagus/edgerunner/commit/9e68d62e6a12338f43150683f840510d9c229bbb) test: read audit events from the host clock
  * [f32f746](https://github.com/yhagus/edgerunner/commit/f32f7465c0767dfb9472ea88c7c45a5bdd6dc30c) test: give the production audit test a qa asset root
  * [539157d](https://github.com/yhagus/edgerunner/commit/539157d8a82ad850170bd6613c11a36e4ccd5bc1) test: replace the remote of a running sync
  * [c615ab0](https://github.com/yhagus/edgerunner/commit/c615ab0da1216738f4a37aa46773ff0b1ac3c570) test: wait for live routes without error channels
  * [86b9be2](https://github.com/yhagus/edgerunner/commit/86b9be2d326447b3f9eed9c713c8ca7f00406180) test: run the dashboard end to end against the real server
  * [283cc20](https://github.com/yhagus/edgerunner/commit/283cc20d8d02e6eac5120d7fc07c5668002c6dc8) test: register auth profile services in the policy test
  * [3320929](https://github.com/yhagus/edgerunner/commit/3320929b4d6fe2eb36df8180eff6c7eb273b1950) test: run the api and worker roles through the harness
  * [75945d8](https://github.com/yhagus/edgerunner/commit/75945d87a498ae6b922fe4eb7f64b18077876127) test: check the access policy of every declared operation
  * [84f4148](https://github.com/yhagus/edgerunner/commit/84f414828fca7bca96e3a1083593035c1323a7cd) test: add a parallel platform harness with cloned databases
  * [9d6c446](https://github.com/yhagus/edgerunner/commit/9d6c446ce84c7029e5305bf4d1d605a7c4b036ee) test: pin email verification and csrf settings the suites rely on
* `mail`
  * [9047e42](https://github.com/yhagus/edgerunner/commit/9047e4272f88c28f5004150e5d99c6ff7a4cdfed) test(mail): wait longer for background work on a busy machine
* `preview`
  * [a773f35](https://github.com/yhagus/edgerunner/commit/a773f358f7f3381ceaf9e16a2982be35d673cc0a) test(preview): drop an unused variable
* `runner`
  * [5c6161d](https://github.com/yhagus/edgerunner/commit/5c6161da6434a56f809d2e975f11bbc8cd4ec689) test(runner): check the order of waiting requests
  * [c37671a](https://github.com/yhagus/edgerunner/commit/c37671a8f69d5a05cc716cded6599cc6cab7b1bd) test(runner): check every error in the contract suite
  * [eba7b61](https://github.com/yhagus/edgerunner/commit/eba7b61c6d1f0f43596d6d3a2f30ae9d2dd92142) test(runner): prove that the engine keeps no output
  * [55d5343](https://github.com/yhagus/edgerunner/commit/55d5343af9dcdcb5645b2e4c95993109bf754356) test(runner): fix lint findings
  * [236cdad](https://github.com/yhagus/edgerunner/commit/236cdad016f1b980aa60808dd0e5ffc2a795b85c) test(runner): script a fake runner that speaks the protocol
* `takeover`
  * [7ddfd81](https://github.com/yhagus/edgerunner/commit/7ddfd81fe540a92339db118423b66e03759fddc4) test(takeover): signal the script only once it can be paused
* `web`
  * [3d2a419](https://github.com/yhagus/edgerunner/commit/3d2a419ff06fdff3f81970b722c30b13d20fec19) test(web): choose the last day once the first one counts
  * [0fd6581](https://github.com/yhagus/edgerunner/commit/0fd6581821ba438ac16c661586dc01b38b53cb20) test(web): keep late runs from blocking the next spec
  * [ab6f397](https://github.com/yhagus/edgerunner/commit/ab6f3978b1cdba26b5f6c3aed4091516f715ef65) test(web): wait for a deletion before reloading the page
  * [7595760](https://github.com/yhagus/edgerunner/commit/759576000f816c58b4ad7eece8788e693ac4a9c5) test(web): cover files withheld because of an unknown session
  * [36a9eea](https://github.com/yhagus/edgerunner/commit/36a9eea1bf7f99053b8072ddc505015222b19bb2) test(web): cover a lost conversation and the slice limits
  * [74317b9](https://github.com/yhagus/edgerunner/commit/74317b9b40de53d9be822528db687c1c001fc860) test(web): cover timeouts, scheduled sync and a teammate's Agent Profile
  * [4d94cbc](https://github.com/yhagus/edgerunner/commit/4d94cbc1702316d1102d954ca06c78a2ced93e45) test(web): prove that recorded API answers have content
  * [c0a1bd7](https://github.com/yhagus/edgerunner/commit/c0a1bd70f13544e4712b7e1984b0bad2542de329) test(web): name the state of a live preview
  * [a367abd](https://github.com/yhagus/edgerunner/commit/a367abd53a37b59508e60b9da2f934cb3728c2b8) test(web): let browser tests receive webhooks
  * [6e79691](https://github.com/yhagus/edgerunner/commit/6e796915274c85b28966bfc1111bc888e92dab5f) test(web): cover live previews and document them
  * [57d58bb](https://github.com/yhagus/edgerunner/commit/57d58bb665f323d302dd08125512f080b0fda410) test(web): forward websocket upgrades in the dashboard server
  * [d077224](https://github.com/yhagus/edgerunner/commit/d077224e5145846877eac0d898f198fd1afefb69) test(web): add slow motion to the chat turn fixture
  * [5024fd8](https://github.com/yhagus/edgerunner/commit/5024fd84634ccc2512114f436463df410722e744) test(web): cover runner limits, usage and waiting for a runner
  * [032058e](https://github.com/yhagus/edgerunner/commit/032058ee8614ebc58b4374fb72f61bc00bf2593d) test(web): complete the chat turn fixture after the usage api
  * [66a9ea9](https://github.com/yhagus/edgerunner/commit/66a9ea94a23aa99fa1addfb8a808412d354c4f0c) test(web): cover QA Findings end to end and document their links
  * [db7549d](https://github.com/yhagus/edgerunner/commit/db7549d7810d4513360b28930a5490dae449c437) test(web): cover test runs and artifacts with a real sample run
  * [465c57e](https://github.com/yhagus/edgerunner/commit/465c57ee004d3cf24946c2adf4ea9742c5f4ca72) test(web): cover the chat workspace end to end
  * [f74a264](https://github.com/yhagus/edgerunner/commit/f74a26473c60f82b114e6ddf693ba911ce710b84) test(web): cover QA Asset editing, history and reverts
  * [14cc07a](https://github.com/yhagus/edgerunner/commit/14cc07ae5c140a34399bfe6ca839c45c3739652c) test(web): run browser tests with scripted fake runners
  * [7547838](https://github.com/yhagus/edgerunner/commit/75478380670db2c3f3ebd0bc0447156d653144ca) test(web): open the tracked repositories tab from its link
  * [0f4dc64](https://github.com/yhagus/edgerunner/commit/0f4dc64805e17bbcdc9306b046f5b834816211d5) test(web): cover sync progress, polling and sync errors
  * [f86f888](https://github.com/yhagus/edgerunner/commit/f86f888d14f71f30277330dea34b35ccf9261aba) test(web): paste a list of allowed models
  * [20b8d55](https://github.com/yhagus/edgerunner/commit/20b8d55b290d2447bb6f1744eb87b72caabfbc01) test(web): cover auth profile models and refusals

#### Build and CI
* `general`
  * [6270c70](https://github.com/yhagus/edgerunner/commit/6270c70e7f6a54d94859e1db0dec5e072487b63f) build: run the dashboard and real runners with docker compose up
  * [03ced84](https://github.com/yhagus/edgerunner/commit/03ced843a69f1fedf5bf8839842556d88edbf141) build: tidy go.mod
  * [65dc531](https://github.com/yhagus/edgerunner/commit/65dc531ba35f9a5ba2f960935d3ae72609444e82) build: keep web/ out of the go module and server image
  * [ca23f01](https://github.com/yhagus/edgerunner/commit/ca23f01fd9f29096b74ae80e3e95f381a7ecabc7) build: tidy go.mod
* `runner`
  * [97e7dbf](https://github.com/yhagus/edgerunner/commit/97e7dbfd178b268538a9cec3081fcfa02a842ad3) build(runner): pin the packages baked into the runner image
* `web`
  * [1de37b7](https://github.com/yhagus/edgerunner/commit/1de37b79dcf6a57f5996ef918748f6b0f116d40d) build(web): add on-demand languages and search for code viewing

#### Chores
* `general`
  * [2ed189a](https://github.com/yhagus/edgerunner/commit/2ed189a3b66c88b538cec280dfe2b8511eea3901) chore: stop tracking the typescript build info
  * [4e734a5](https://github.com/yhagus/edgerunner/commit/4e734a536d73d731f6065232c61027d5f49b3760) chore: add kratos scaffold, glossary and architecture decisions
  * [dde9554](https://github.com/yhagus/edgerunner/commit/dde95544f586b809a5ca40c7ea0a407379e277c6) style: order the server services
* `runner`
  * [4e41e8e](https://github.com/yhagus/edgerunner/commit/4e41e8e6d6fd1d136e38c93242bcf6b34fa701c3) style(runner): say when the wait for the window ends

**Full Changelog**: https://github.com/yhagus/edgerunner/commits/v0.1.0
