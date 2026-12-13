let forcedTimeZone: string | undefined;

export function initTimezoneCookie() {
  if (typeof window === "undefined") return;

  if (document.cookie.includes("tz=")) return;

  const tz = Intl.DateTimeFormat().resolvedOptions().timeZone;
  if (!tz) return;

  document.cookie = `tz=${tz}; Path=/; Max-Age=31536000; SameSite=Lax`;
}

export function setForcedTimezone(tz?: string) {
  if (tz && tz.trim() !== "") {
    forcedTimeZone = tz.trim();
    if (typeof window !== "undefined") {
      document.cookie = `tz=${forcedTimeZone}; Path=/; Max-Age=31536000; SameSite=Lax`;
    }
  } else {
    forcedTimeZone = undefined;
  }
}

export function getAppTimezone(): string | undefined {
  return forcedTimeZone;
}

function getDatePartsInTimeZone(date: Date, timeZone: string) {
  const parts = new Intl.DateTimeFormat("en-CA", {
    timeZone,
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
    hourCycle: "h23",
  }).formatToParts(date);

  const get = (type: Intl.DateTimeFormatPartTypes) =>
    parts.find((p) => p.type === type)?.value ?? "00";

  const rawHour = get("hour");
  const hour = rawHour === "24" ? "00" : rawHour;

  return {
    year: get("year"),
    month: get("month"),
    day: get("day"),
    hour,
    minute: get("minute"),
    second: get("second"),
  };
}

function getTimeZoneOffsetMs(date: Date, timeZone: string): number {
  const p = getDatePartsInTimeZone(date, timeZone);
  const asUTC = Date.UTC(
    Number(p.year),
    Number(p.month) - 1,
    Number(p.day),
    Number(p.hour),
    Number(p.minute),
    Number(p.second),
  );
  return asUTC - Math.floor(date.getTime() / 1000) * 1000;
}

export function formatDateForDatetimeLocal(
  date: Date,
  timeZone: string | undefined = forcedTimeZone,
): string {
  if (timeZone) {
    const p = getDatePartsInTimeZone(date, timeZone);
    return `${p.year}-${p.month}-${p.day}T${p.hour}:${p.minute}`;
  }
  const pad = (n: number) => n.toString().padStart(2, "0");
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(
    date.getDate(),
  )}T${pad(date.getHours())}:${pad(date.getMinutes())}`;
}

export function parseDatetimeLocal(
  value: string,
  timeZone: string | undefined = forcedTimeZone,
): Date | null {
  if (!value) return null;
  if (!timeZone) {
    const d = new Date(value);
    return Number.isNaN(d.getTime()) ? null : d;
  }

  const match = value.match(
    /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2})(?::(\d{2}))?$/,
  );
  if (!match) return null;

  const year = Number(match[1]);
  const month = Number(match[2]);
  const day = Number(match[3]);
  const hour = Number(match[4]);
  const minute = Number(match[5]);
  const second = match[6] ? Number(match[6]) : 0;

  const utcGuess = Date.UTC(year, month - 1, day, hour, minute, second);
  const offset1 = getTimeZoneOffsetMs(new Date(utcGuess), timeZone);
  let target = utcGuess - offset1;
  const offset2 = getTimeZoneOffsetMs(new Date(target), timeZone);
  if (offset2 !== offset1) {
    target = utcGuess - offset2;
  }
  return new Date(target);
}

export function formatDate(
  date: Date,
  options?: Intl.DateTimeFormatOptions,
  timeZone: string | undefined = forcedTimeZone,
): string {
  return date.toLocaleDateString(undefined, {
    ...options,
    ...(timeZone ? { timeZone } : {}),
  });
}

export function formatTime(
  date: Date,
  options?: Intl.DateTimeFormatOptions,
  timeZone: string | undefined = forcedTimeZone,
): string {
  return date.toLocaleTimeString(undefined, {
    ...options,
    ...(timeZone ? { timeZone } : {}),
  });
}

export function formatDateTime(
  date: Date,
  options?: Intl.DateTimeFormatOptions,
  timeZone: string | undefined = forcedTimeZone,
): string {
  return date.toLocaleString(undefined, {
    ...options,
    ...(timeZone ? { timeZone } : {}),
  });
}
