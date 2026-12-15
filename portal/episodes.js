export const pageSize = 25;

// Use the browser offset at each boundary, including across daylight saving
// changes. The archive compares inclusive timestamps at nanosecond precision.
function boundary(params, name) {
  const day = params.get(name);
  if (!day) return;
  const offset = Number(params.get(name + "Offset"));
  const date = new Date(day + "T00:00:00Z");
  if (!/^\d{4}-\d\d-\d\d$/.test(day) || !Number.isFinite(date.getTime()) ||
      date.toISOString().slice(0, 10) !== day || !Number.isInteger(offset) || Math.abs(offset) > 840) {
    throw new RangeError("Choose a valid date range.");
  }
  if (name === "to") date.setUTCHours(23, 59, 59, 999);
  date.setUTCMinutes(date.getUTCMinutes() + offset);
  return date.toISOString().replace(".999Z", ".999999999Z");
}

export function episodeQuery(params) {
  const query = (params.get("q") || "").trim();
  const phrase = (params.get("phrase") || "").trim();
  const conversation = (params.get("conversation") || "").trim();
  const since = boundary(params, "from");
  const until = boundary(params, "to");
  const offset = Number(params.get("offset"));
  if (!Number.isSafeInteger(offset) || offset < 0) throw new RangeError("Invalid page. Start a new search.");
  if (since && until && Date.parse(since) > Date.parse(until)) throw new RangeError("Choose an end date on or after the start date.");
  const citation = /^episode:([\w-]+)$/i.exec(query);
  const ref = (params.get("id") || "").trim();
  const id = ref ? ref.replace(/^episode:/i, "") : citation?.[1];
  if (ref && !/^[\w-]+$/.test(id)) throw new RangeError("Enter a valid episode ID or citation.");
  if (ref && citation && citation[1] !== id) throw new RangeError("Use one episode ID at a time.");
  if ([query, phrase, ref, conversation].some(value => value.length > 500)) throw new RangeError("Use up to 500 characters per field.");
  return {
    limit: pageSize, offset,
    ...(query && !citation ? { query } : { newest_first: true }),
    ...(phrase && { phrase }),
    ...(since && { since }),
    ...(until && { until }),
    ...(id && { ids: [id] }),
    ...(conversation && { conversation_id: conversation }),
  };
}
