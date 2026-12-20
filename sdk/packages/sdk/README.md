# @polis-pub/sdk

Build a website on a [polis](https://polis.pub) site: read its signed posts, comments, follows and network
from the site's own published files, render them your own way, refresh when the owner publishes (a signed
webhook), and carry polis's comments and follows.

```sh
npm install @polis-pub/sdk
```

```js
import { createPolis } from '@polis-pub/sdk';
const polis = createPolis({ site: 'https://vdibart.polis.pub', display: 'https://vdibart.com' });
const posts = await polis.getPosts();
const post = await polis.getPost(posts[0]);
```

Works against any polis site, on polis.pub or self-hosted. Start with [AGENTS.md](AGENTS.md): written for the
agent (or person) building the site. With Next.js, add `@polis-pub/next`.

Licensed under [Apache-2.0](LICENSE).
