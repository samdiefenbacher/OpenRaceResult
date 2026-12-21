// Live feed from /ws: reader status, passings, runs, raw device lines.
import { api, type Passing, type ReaderStatus, type Run, type DeliveryStats, type Participant } from './api.ts';

type RawLine = { dir: 'rx' | 'tx'; line: string; at: string };

export const live = $state({
	connected: false,
	status: null as ReaderStatus | null,
	passings: [] as Passing[],
	runs: [] as Run[],
	raw: [] as RawLine[],
	fresh: 0, // id of the newest passing, for a brief highlight
	armed: 0, // participant waiting for a chip read
	assigned: null as { participant: Participant; transponder: string } | null,
	assignError: '',
	deliveries: {} as Record<number, DeliveryStats>,
	schedule: 0 // bumps when sessions, heats or filed runs change
});

const MAX_ROWS = 300;
const MAX_RAW = 400;
let started = false;

export async function refresh() {
	const [passings, runs, st, raw] = await Promise.all([
		api.get<Passing[]>('/api/passings?limit=' + MAX_ROWS),
		api.get<Run[]>('/api/runs'),
		api.get<{ reader: ReaderStatus; assign: number }>('/api/status'),
		api.get<RawLine[]>('/api/raw')
	]);
	live.raw = raw.slice(-MAX_RAW);
	live.passings = passings;
	live.runs = runs;
	live.status = st.reader;
	live.armed = st.assign;
}

export function startLive() {
	if (started) return;
	started = true;
	refresh().catch(() => {});
	connect();
}

function connect() {
	const proto = location.protocol === 'https:' ? 'wss' : 'ws';
	const ws = new WebSocket(`${proto}://${location.host}/ws`);
	ws.onopen = () => {
		live.connected = true;
		refresh().catch(() => {});
	};
	ws.onclose = () => {
		live.connected = false;
		setTimeout(connect, 1500);
	};
	ws.onmessage = (e) => {
		const ev = JSON.parse(e.data);
		switch (ev.type) {
			case 'status':
				live.status = ev.data;
				break;
			case 'passing': {
				const p: Passing = ev.data.passing;
				live.passings = [p, ...live.passings].slice(0, MAX_ROWS);
				live.fresh = p.id;
				if (ev.data.run) {
					live.runs = [ev.data.run, ...live.runs.filter((r) => r.finish_id !== ev.data.run.finish_id)];
					live.schedule++;
				}
				break;
			}
			case 'raw':
				live.raw = [...live.raw, { ...ev.data, at: ev.at }].slice(-MAX_RAW);
				break;
			case 'assign':
				if ('armed' in ev.data) live.armed = ev.data.armed;
				if (ev.data.participant) {
					live.armed = 0;
					live.assignError = '';
					live.assigned = { participant: ev.data.participant, transponder: ev.data.transponder };
				}
				if (ev.data.error) {
					live.armed = 0;
					live.assignError = ev.data.error;
				}
				break;
			case 'schedule':
				live.schedule++;
				break;
			case 'delivery':
				live.deliveries[ev.data.destination_id] = ev.data.stats;
				break;
		}
	};
}
