import { useCallback, useEffect, useState, useSyncExternalStore } from 'react';
import { type Fault, type Incident, callLog, readJSON, shop } from './api';

const OFF: Fault = { mode: 'off', share: 1 };

/**
 * What the staff see: things to break, and every request this page made with
 * its trace in FeatureTrace. A fault is in the service, so the load script
 * and other browsers meet it too.
 */
export function Backstage({ dashboard, onClose }: { dashboard: string; onClose: () => void }) {
  const calls = useSyncExternalStore(callLog.subscribe, callLog.read);
  const [incidents, setIncidents] = useState<Incident[]>([]);
  const [faults, setFaults] = useState<Record<string, Fault>>({});
  const [problem, setProblem] = useState('');

  const look = useCallback(async (all: Incident[]) => {
    const services = [...new Set(all.map((one) => one.service))];
    const now = await Promise.all(services.map((service) => shop.fault(service)));
    setFaults(Object.fromEntries(services.map((service, i) => [service, now[i].ok ? now[i].data : OFF])));
  }, []);
  useEffect(() => {
    readJSON<Incident[]>('/incidents.json').then((all) => {
      setIncidents(all ?? []);
      if (all) look(all);
    });
  }, [look]);

  const isOn = ({ service, fault }: Incident) => {
    const now = faults[service] ?? OFF;
    return now.mode === fault.mode && (now.only ?? '') === (fault.only ?? '');
  };

  async function toggle(incident: Incident) {
    const set = await shop.setFault(incident.service, isOn(incident) ? OFF : incident.fault);
    setProblem(set.ok ? '' : `${incident.title}: ${set.error}`);
    if (set.ok) setFaults((all) => ({ ...all, [incident.service]: set.data }));
  }

  const visible = calls.filter((call) => !call.path.startsWith('/chaos/'));
  return (
    <aside className="backstage" aria-label="Behind the counter">
      <div className="backstage-top">
        <h2>Behind the counter</h2>
        <button type="button" className="plain" onClick={onClose}>
          Close
        </button>
      </div>
      <p>
        {dashboard ? (
          <a href={dashboard} target="_blank" rel="noreferrer">
            Open FeatureTrace
          </a>
        ) : null}
      </p>

      <h3>Your requests</h3>
      {visible.length === 0 ? <p>None yet.</p> : null}
      <ol className="calls">
        {visible.slice(0, 9).map((call) => (
          <li key={call.key} className={call.status === 0 || call.status >= 500 ? 'failed' : call.status >= 400 ? 'refused' : ''}>
            <span className="code">{call.status || 'none'}</span>
            <span className="path" title={call.path}>
              {call.method} {call.path}
            </span>
            <span className="ms">{call.ms} ms</span>
            {call.traceId && dashboard ? (
              <a href={`${dashboard}/logs?trace_id=${call.traceId}`} target="_blank" rel="noreferrer" aria-label={`Trace of ${call.method} ${call.path}`}>
                trace
              </a>
            ) : (
              <span />
            )}
          </li>
        ))}
      </ol>
      <p className="hint">Checkouts, failures, slow requests and gold readers are always kept. Of the rest, about one trace in twenty is.</p>

      <h3>Break something</h3>
      {problem ? <p className="failed">{problem}</p> : null}
      <ul className="incidents">
        {incidents.map((one) => {
          const on = isOn(one);
          return (
            <li key={one.id} className={on ? 'on' : ''}>
              <button type="button" role="switch" aria-checked={on} onClick={() => toggle(one)}>
                <span>{one.title}</span>
                <i aria-hidden="true" />
              </button>
              {on ? (
                <p>
                  {one.what} {one.look}{' '}
                  <a href={dashboard + one.page} target="_blank" rel="noreferrer">
                    See it in FeatureTrace
                  </a>
                </p>
              ) : null}
            </li>
          );
        })}
      </ul>
    </aside>
  );
}
