# Lessons

- Never push to main until I say "push". Finish, test, commit locally.
- Releases only via GitHub releases; never send APKs in chat.
- Lost work: 3.21.0 was built but never committed, and a moved session dropped it. Commit as soon as a part works and push it to a side branch (never main without "push").
- Accessory mockup had hats floating or off-head: I checked only the small sheet. Zoom into every body x accessory before sending a design.
- Overwrote an existing test file with a new one. Cause: wrote without looking. Rule: check the path exists before creating a file.
- Assistant modes never switched on: automatic was off by default and Samsung reading was never confirmed on the phone. Rule: ship a feature working by default and give it a fallback when it depends on an undocumented interface.
- Shipped a notification-free wake test that could never run: the assistant service XML lacked recognitionService and I didn't check it. Rule: before building on a system role, check its manifest requirements, and show in the app when a switch can't take effect.
- "Ignore app alerts" filtered only notifications, so the ignored app's alarm still showed. Cause: read "alerts" as notifications only. Rule: a filter covers every place the brief names that app.
- An app note put inside the user's message was read as the user's own text ("the dates you provided"). Rule: text the app adds to a message says who wrote it.
- The brief showed tomorrow's reminder as today's: every pending reminder went to the model to judge. Rule: filter by date in code before the model sees the data.
- Sent Naor to a Weather Channel sign-up that refuses Israel (US and Canada only). Cause: took the free-key banner as open to everyone. Rule: check a service's eligibility by country before recommending or building on it.
- Two events added in one reply were saved twice, once on the wrong day: all calls ran at once before the date fix. Rule: only reads run side by side; changes run one at a time, after their checks.
