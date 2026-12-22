# Wiki portal

In the signed-in portal, choose **Manage networks → Share** and enter an
existing user's verified email. Access starts immediately. No email is sent.
Members can read earlier memories and saved conversations, contribute new
ones, and edit or delete wikis. Joining leaves their default unchanged.
If a name is taken, the new alias gets a suffix such as `-2`.

Under **Manage networks**, owners see each shared network's **Members**
section with a count and a **Remove** button next to each email.
Members can choose **Leave**.
Contributions stay in the network. If access ends for a member's default,
Ayestar uses their oldest private network or creates one if needed.

With System2 running, start the portal from the repo root.

```sh
npm --prefix portal install
npm --prefix portal start
```

Open [Wikis](http://127.0.0.1:8082) and press `/` to focus the search box.
Type a question, name or phrase. Titles and IDs filter immediately. After a
short pause, System2 ranks matches by meaning and keywords across titles,
introductions, headings and section text. Select a result to open the relevant
section. Escape clears the search. Click a numbered citation or a reference to
read the archived episode and see its metadata.

Choose **Edit wiki** to change the title or Markdown. The page ID stays the same.
Keep an opening summary, at least one inline citation, and a final `## References`
section containing its definition. If the page changed while you were editing,
copy your draft before reloading.

Choose **Delete** to remove a wiki. Other wikis and original episodes remain.
Links pointing to a deleted wiki will stop working.

[Episodes](http://127.0.0.1:8082/episodes) shows recent memories. Type a question,
name or phrase and press Enter. Results are ranked by meaning with a boost for
exact phrases. If the embedding service is unavailable, the page indicates that
it is matching individual words. **Advanced** optionally narrows searches or
recent episodes by inclusive local dates, exact phrase, episode ID or citation,
and conversation ID. **Details** opens the same source dialog as a wiki citation.
Copy the citation or see other episodes from that conversation there.

Run the updated portal and System2 together. The portal reads episodes and reads
and writes wikis through System2 at `http://127.0.0.1:8081/mcp`.
Set `SYSTEM2_MCP_URL` for another endpoint or `PORTAL_HOST` and `PORTAL_PORT`
to change the listener.

Each page shows its creation time, last edit, and source count. Older wikis
use their file modification time for the last edit and show an unrecorded
creation time. New saves persist timestamps with the page. Wiki, activity, and episode times
use the viewer’s browser timezone. Server-rendered times use UTC until JavaScript runs.

Open [Activity](http://127.0.0.1:8082/activity) for the latest 100
supervisor events, newest first. Finished runs include the harness-reported
USD cost, model, session ID, duration and report when available.
