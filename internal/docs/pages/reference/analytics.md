# Usage analytics

> What Bento counts and sends, what a report never holds, how to check it yourself, and how to turn the counts off.

Page: https://bento.threedots.tech/docs/reference/analytics/

Bento sends anonymous usage counts to Three Dots Labs. Everything about them is public: the report schema, the code that builds it, and the server that receives it.

## What a report holds {#what-a-report-holds}

* Numbers only: how often each part of Bento was used since the previous report.
* Basic machine info, rounded down so it can’t single you out. Never the chip name or exact sizes.
* Places in Bento’s own code where something failed.
* Settings you picked from a dropdown or toggled on and off. Never custom names, numbers you typed, or appearance choices like fonts.
* Bento’s version. A build from source reports itself as a local build.
* An install ID of 16 random bytes, generated the first time Bento runs. Nothing from your computer goes into it: no files, keys, or sign-ins.

## What a report never holds {#what-a-report-never-holds}

* Text of any kind: no code, prompts, file paths, or names of repositories, branches, or spaces. A test fails the build if the format gets a text field (`TestFormat_HasNoText`).
* Anything you typed, copied, pasted, or scrolled.
* Programming languages outside the popular list. Rare languages are recorded as “other” so they can’t identify you.
* Your IP address. Cloudflare sits in front of the server, uses your IP only for rate limiting, and forwards only the country. The server never sees your IP address.
* How you use other products: agents you run outside Bento, your chats, or other apps on your account.

## Check it yourself {#check-it-yourself}

* **Settings › Analytics** shows what has been counted so far and every report generated.
* The report format is a public protobuf schema: [proto/bento/reports/v1](https://github.com/ThreeDotsLabs/bento/tree/main/proto/bento/reports/v1). Each [release](https://github.com/ThreeDotsLabs/bento/releases) also includes `report-format.binpb` alongside the downloads.
* The server that receives reports is also public: [backend/analytics](https://github.com/ThreeDotsLabs/bento/tree/main/backend/analytics). It keeps only the fields defined in the schema and drops everything else.

## Turn it off {#turn-it-off}

Analytics are on by default. Turn them off in any of these ways:

* Toggle the switch in **Settings › Analytics**.
* Set `DO_NOT_TRACK` to anything other than `0` or `false`, or set `BENTO_ANALYTICS=0`, in Bento’s environment.
* Set `CI` to anything other than `0` or `false` (Bento sends nothing on CI machines).
