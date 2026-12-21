// Typed client for the OpenRaceResult local API.

export type Participant = {
	id: number;
	bib: string;
	first_name: string;
	last_name: string;
	category: string;
	transponder: string;
};

export type PassingDetail = {
	passing_no: number;
	transponder: string;
	date: string;
	time: string;
	hits: number;
	rssi: number;
	is_active: boolean;
	channel?: number;
	loop_id?: number;
	loop_only?: boolean;
	stored?: boolean;
	battery?: number;
	temperature?: number;
	wakeup_counter?: number;
	box_name?: string;
	box_id?: string;
	file_number?: number;
};

export type Passing = {
	id: number;
	source: string;
	transponder: string;
	timestamp: string;
	timing_point: string;
	flag: '' | 'repeat' | 'assign';
	received_at: string;
	raw: string;
	detail: PassingDetail;
	participant: Participant | null;
};

export type RunSplit = { point: string; at: string; elapsed_ms: number; sector_ms: number };

export type Run = {
	transponder: string;
	participant: Participant | null;
	start_id: number;
	finish_id: number;
	start: string;
	finish: string;
	elapsed_ms: number;
	run_no: number;
	splits?: RunSplit[];
	session_id: number;
};

export type CoursePoint = {
	name: string;
	role?: 'start' | 'split' | 'finish';
	source: 'loop' | 'box';
	loop_id?: number;
	box_id?: string;
	distance_m?: number;
};

export type SessionKind = 'practice' | 'qualifying' | 'heats' | 'final';

export type Session = {
	id: number;
	name: string;
	kind: SessionKind;
	day: number;
	position: number;
	status: 'upcoming' | 'running' | 'done';
	max_runs: number;
	advance: number;
	heat_size: number;
	category: string;
	runs: number;
};

export type Standing = {
	rank: number;
	transponder: string;
	participant: Participant | null;
	runs: Run[];
	extra: number;
	best: Run;
	gap_ms: number;
	advances: boolean;
};

export type HeatLine = { participant: Participant; seed: number; place: number; run: Run | null; advances: boolean };
export type Heat = { no: number; riders: HeatLine[] };
export type SessionResults = { session: Session; standings?: Standing[]; heats?: Heat[]; unseeded?: Run[] };
export type RaceDay = { day: number; date: string };

export type DeviceStatus = {
	date: string;
	time: string;
	has_power: boolean;
	antennas: boolean[] | null;
	operation_mode: boolean;
	file_number: number;
	gps_fix: boolean;
	latitude?: string;
	longitude?: string;
	reader_healthy: boolean;
	battery_charge: number;
	board_temp?: number;
	reader_temp?: number;
	uhf_frequency?: string;
	active_connected: boolean;
	loop_channel?: string;
	loop_id?: string;
	loop_power?: string;
	loop_connected?: boolean;
	loop_under_power?: boolean;
	time_running?: boolean;
	time_source?: string;
	in_standby?: boolean;
	error_flags: number;
	errors: string[];
	external_12v?: number;
	fields: string[];
};

export type ReaderStatus = {
	state: 'stopped' | 'connecting' | 'connected' | 'error';
	source: string;
	detail: string;
	error?: string;
	since: string;
	last_line?: string;
	lines: number;
	passings: number;
	protocol?: string;
	device_time?: string;
	firmware?: string;
	mode?: string;
	device?: DeviceStatus;
	active_status?: string[];
	status_at?: string;
};

export type LoopPoint = { loop_id: number; name: string };

export type Settings = {
	event_name: string;
	event_date: string;
	timing_point: string;
	loop_points: LoopPoint[];
	loop_default: string;
	start_point: string;
	finish_point: string;
	max_run_seconds: number;
	event_days: number;
	course: CoursePoint[];
	min_run_seconds: number;
	timezone: string;
	source_type: 'serial' | 'tcp' | 'simulator';
	serial_port: string;
	baud_rate: number;
	tcp_address: string;
	mode: 'decoder' | 'listen';
	auto_start: boolean;
	dedupe_seconds: number;
};

export type DeliveryStats = { pending: number; delivered: number; failed: number; skipped: number; last_error: string };

export type Destination = {
	id: number;
	name: string;
	kind: 'webhook' | 'template';
	url: string;
	method: string;
	headers: Record<string, string>;
	secret: string;
	body: string;
	batch_size: number;
	only_known: boolean;
	enabled: boolean;
	stats?: DeliveryStats;
};

export type Found = {
	source: 'serial' | 'tcp';
	address: string;
	firmware?: string;
	status?: DeviceStatus;
	lines: string[];
	speaks_protocol: boolean;
};

async function req<T>(method: string, path: string, body?: unknown, raw = false): Promise<T> {
	const res = await fetch(path, {
		method,
		headers: body !== undefined && !raw ? { 'Content-Type': 'application/json' } : undefined,
		body: body === undefined ? undefined : raw ? (body as BodyInit) : JSON.stringify(body)
	});
	const data = await res.json().catch(() => ({}));
	if (!res.ok) throw new Error(data.error ?? `HTTP ${res.status}`);
	return data as T;
}

export const api = {
	get: <T>(p: string) => req<T>('GET', p),
	post: <T>(p: string, b?: unknown) => req<T>('POST', p, b ?? {}),
	put: <T>(p: string, b: unknown) => req<T>('PUT', p, b),
	del: <T>(p: string) => req<T>('DELETE', p),
	upload: <T>(p: string, text: string) => req<T>('POST', p, text, true)
};

export function fmtElapsed(ms: number): string {
	const h = Math.floor(ms / 3600000);
	const m = Math.floor(ms / 60000) % 60;
	const s = Math.floor(ms / 1000) % 60;
	const f = String(ms % 1000).padStart(3, '0');
	return h > 0 ? `${h}:${String(m).padStart(2, '0')}:${String(s).padStart(2, '0')}.${f}` : `${m}:${String(s).padStart(2, '0')}.${f}`;
}

export function fmtClock(iso: string): string {
	const d = new Date(iso);
	if (isNaN(d.getTime())) return '';
	return d.toLocaleTimeString([], { hour12: false }) + '.' + String(d.getMilliseconds()).padStart(3, '0');
}

export const kindLabel: Record<SessionKind, string> = {
	practice: 'Practice',
	qualifying: 'Qualifying',
	heats: 'Heat round',
	final: 'Final'
};

export function dayLabel(d: RaceDay, total: number) {
	const date = new Date(d.date + 'T12:00').toLocaleDateString(undefined, { weekday: 'short', month: 'short', day: 'numeric' });
	return total > 1 ? `Day ${d.day}, ${date}` : date;
}

export function who(p: Participant | null): string {
	if (!p) return '';
	return [p.first_name, p.last_name].filter(Boolean).join(' ');
}
