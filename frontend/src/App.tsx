import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import {
  ReactFlow,
  Background,
  Controls,
  type Node,
  type Edge,
} from "@xyflow/react";
import {
  LineChart,
  Line,
  XAxis,
  YAxis,
  CartesianGrid,
  Tooltip,
  Legend,
  ResponsiveContainer,
} from "recharts";
import {
  api,
  defaultRules,
  formatPct,
  type CompareResult,
  type Condition,
  type Faction,
  type Job,
  type Relationship,
  type Rules,
  type SimEvent,
  type SimState,
  type Snapshot,
  type Timeline,
  type Universe,
  type User,
} from "./api";

// ---------- small utilities ----------

function num(v: string): number {
  const n = Number(v);
  return Number.isFinite(n) ? Math.trunc(n) : 0;
}

const METRICS = ["population", "food", "energy", "materials", "technology", "stability"] as const;
type Metric = (typeof METRICS)[number];

const FIELDS = ["population", "food", "energy", "materials", "technology", "stability", "tick", "relationship"] as const;
const OPS = ["gt", "gte", "lt", "lte", "eq", "neq"] as const;
const EFFECT_FIELDS = ["food", "energy", "materials", "population", "technology", "stability", "relationship"] as const;
const RATE_FIELDS = [
  "food_production_per_pop",
  "food_consumption_per_pop",
  "energy_production_per_pop",
  "energy_consumption_per_pop",
  "growth_bps",
  "decline_bps",
  "shortage_stability_penalty",
  "stability_recovery",
  "technology_growth",
] as const;

function ErrorBanner({ message }: { message: string | null }) {
  if (!message) return null;
  return (
    <div role="alert" className="mb-4 rounded-md border border-red-300 bg-red-50 px-4 py-3 text-sm text-red-800 dark:border-red-700 dark:bg-red-950 dark:text-red-200">
      {message}
    </div>
  );
}

function ConfirmDialog({
  title,
  body,
  confirmLabel = "Confirm",
  onCancel,
  onConfirm,
}: {
  title: string;
  body: string;
  confirmLabel?: string;
  onCancel: () => void;
  onConfirm: () => void;
}) {
  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4" role="dialog" aria-modal="true" aria-label={title}>
      <div className="w-full max-w-md rounded-xl bg-white p-5 shadow-xl dark:bg-slate-900">
        <h2 className="text-lg font-semibold text-slate-900 dark:text-slate-100">{title}</h2>
        <p className="mt-2 text-sm text-slate-600 dark:text-slate-300">{body}</p>
        <div className="mt-5 flex justify-end gap-2">
          <button type="button" className="btn-ghost" onClick={onCancel}>
            Cancel
          </button>
          <button type="button" className="btn-danger" onClick={onConfirm}>
            {confirmLabel}
          </button>
        </div>
      </div>
    </div>
  );
}

interface WizardFaction {
  client_ref: string;
  name: string;
  description: string;
  population: number;
  food: number;
  energy: number;
  materials: number;
  technology: number;
  stability: number;
}

const emptyWizardFaction = (i: number): WizardFaction => ({
  client_ref: `f${i}`,
  name: "",
  description: "",
  population: 100,
  food: 100,
  energy: 100,
  materials: 100,
  technology: 10,
  stability: 500,
});

// ---------- Auth ----------

function AuthPage({ onAuthed }: { onAuthed: (u: User) => void }) {
  const [mode, setMode] = useState<"login" | "register">("login");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [name, setName] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    setError(null);
    setBusy(true);
    try {
      const u =
        mode === "register"
          ? await api.register(email.trim(), password, name.trim())
          : await api.login(email.trim(), password);
      onAuthed(u);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Authentication failed");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="flex min-h-screen items-center justify-center bg-slate-100 p-4 dark:bg-slate-950">
      <div className="w-full max-w-md">
        <div className="mb-6 text-center">
          <h1 className="text-3xl font-bold tracking-tight text-slate-900 dark:text-white">Chronos</h1>
          <p className="mt-1 text-sm text-slate-500 dark:text-slate-400">Branching universe simulation engine</p>
        </div>
        <form className="card" onSubmit={submit}>
          <ErrorBanner message={error} />
          <div className="mb-4 flex gap-2" role="tablist" aria-label="Authentication mode">
            <button type="button" role="tab" aria-selected={mode === "login"} className={mode === "login" ? "btn-primary flex-1" : "btn-ghost flex-1"} onClick={() => setMode("login")}>
              Log in
            </button>
            <button type="button" role="tab" aria-selected={mode === "register"} className={mode === "register" ? "btn-primary flex-1" : "btn-ghost flex-1"} onClick={() => setMode("register")}>
              Register
            </button>
          </div>
          {mode === "register" && (
            <div className="mb-3">
              <label className="label" htmlFor="display-name">Display name</label>
              <input id="display-name" className="field" value={name} onChange={(e) => setName(e.target.value)} autoComplete="name" />
            </div>
          )}
          <div className="mb-3">
            <label className="label" htmlFor="email">Email</label>
            <input id="email" type="email" required className="field" value={email} onChange={(e) => setEmail(e.target.value)} autoComplete="email" />
          </div>
          <div className="mb-4">
            <label className="label" htmlFor="password">Password</label>
            <input id="password" type="password" required minLength={8} className="field" value={password} onChange={(e) => setPassword(e.target.value)} autoComplete={mode === "register" ? "new-password" : "current-password"} />
          </div>
          <button type="submit" className="btn-primary w-full" disabled={busy}>
            {busy ? "Please wait…" : mode === "register" ? "Create account" : "Log in"}
          </button>
        </form>
      </div>
    </div>
  );
}

// ---------- Dashboard + wizard ----------

function CreateWizard({ onCreated, onCancel }: { onCreated: () => void; onCancel: () => void }) {
  const [step, setStep] = useState(0);
  const [name, setName] = useState("");
  const [description, setDescription] = useState("");
  const [seed, setSeed] = useState(1);
  const [factions, setFactions] = useState<WizardFaction[]>([emptyWizardFaction(1)]);
  const [rels, setRels] = useState<{ source: string; target: string; score: number }[]>([]);
  const [rules, setRules] = useState<Rules>(defaultRules());
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  function setFaction(i: number, patch: Partial<WizardFaction>) {
    setFactions((prev) => prev.map((f, idx) => (idx === i ? { ...f, ...patch } : f)));
  }

  async function create() {
    setError(null);
    if (!name.trim()) {
      setError("Universe name is required.");
      setStep(0);
      return;
    }
    if (factions.some((f) => !f.name.trim())) {
      setError("Every faction needs a name.");
      setStep(1);
      return;
    }
    setBusy(true);
    try {
      await api.createUniverse({
        name: name.trim(),
        description,
        seed,
        factions: factions.map((f) => ({ ...f, name: f.name.trim() })),
        relationships: rels.map((r) => ({ source_ref: r.source, target_ref: r.target, score: r.score })),
        rules,
      });
      onCreated();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Creation failed");
    } finally {
      setBusy(false);
    }
  }

  const titles = ["Universe details", "Factions", "Relationships & rules"];

  return (
    <div className="card mb-6">
      <div className="mb-4 flex items-center justify-between">
        <h2 className="text-lg font-semibold text-slate-900 dark:text-slate-100">Create universe — {titles[step]}</h2>
        <button type="button" className="btn-ghost" onClick={onCancel}>Cancel</button>
      </div>
      <ErrorBanner message={error} />
      <div className="mb-4 flex gap-2" aria-label="Wizard steps">
        {titles.map((t, i) => (
          <span key={t} className={`rounded-full px-3 py-1 text-xs font-medium ${i === step ? "bg-blue-600 text-white" : "bg-slate-200 text-slate-600 dark:bg-slate-700 dark:text-slate-300"}`}>
            {i + 1}. {t}
          </span>
        ))}
      </div>

      {step === 0 && (
        <div className="grid gap-3 sm:grid-cols-2">
          <div>
            <label className="label" htmlFor="w-name">Name *</label>
            <input id="w-name" className="field" value={name} onChange={(e) => setName(e.target.value)} placeholder="The Shattered Accord" />
          </div>
          <div>
            <label className="label" htmlFor="w-seed">Simulation seed</label>
            <input id="w-seed" type="number" className="field" value={seed} onChange={(e) => setSeed(num(e.target.value))} />
          </div>
          <div className="sm:col-span-2">
            <label className="label" htmlFor="w-desc">Description</label>
            <textarea id="w-desc" className="field" rows={3} value={description} onChange={(e) => setDescription(e.target.value)} />
          </div>
        </div>
      )}

      {step === 1 && (
        <div className="space-y-4">
          {factions.map((f, i) => (
            <fieldset key={f.client_ref} className="rounded-lg border border-slate-200 p-3 dark:border-slate-700">
              <legend className="px-1 text-sm font-semibold text-slate-700 dark:text-slate-200">Faction {i + 1}</legend>
              <div className="grid gap-2 sm:grid-cols-4">
                <div className="sm:col-span-2">
                  <label className="label" htmlFor={`wf-${i}-name`}>Name *</label>
                  <input id={`wf-${i}-name`} className="field" value={f.name} onChange={(e) => setFaction(i, { name: e.target.value })} />
                </div>
                <div className="sm:col-span-2">
                  <label className="label" htmlFor={`wf-${i}-desc`}>Description</label>
                  <input id={`wf-${i}-desc`} className="field" value={f.description} onChange={(e) => setFaction(i, { description: e.target.value })} />
                </div>
                {(
                  [
                    ["population", "Population"],
                    ["food", "Food"],
                    ["energy", "Energy"],
                    ["materials", "Materials"],
                    ["technology", "Technology (0–1000)"],
                    ["stability", "Stability (0–1000)"],
                  ] as [keyof WizardFaction, string][]
                ).map(([key, label]) => (
                  <div key={key}>
                    <label className="label" htmlFor={`wf-${i}-${key}`}>{label}</label>
                    <input
                      id={`wf-${i}-${key}`}
                      type="number"
                      min={0}
                      className="field"
                      value={String(f[key])}
                      onChange={(e) => setFaction(i, { [key]: num(e.target.value) } as Partial<WizardFaction>)}
                    />
                  </div>
                ))}
              </div>
              {factions.length > 1 && (
                <button
                  type="button"
                  className="btn-ghost mt-2"
                  onClick={() => setFactions((prev) => prev.filter((_, idx) => idx !== i))}
                >
                  Remove faction
                </button>
              )}
            </fieldset>
          ))}
          <button
            type="button"
            className="btn-ghost"
            onClick={() => setFactions((prev) => [...prev, emptyWizardFaction(prev.length + 1)])}
          >
            + Add faction
          </button>
        </div>
      )}

      {step === 2 && (
        <div className="space-y-4">
          <div>
            <h3 className="mb-2 text-sm font-semibold text-slate-800 dark:text-slate-100">Diplomatic relationships</h3>
            {factions.length < 2 ? (
              <p className="text-sm text-slate-500">Add at least two factions to configure relationships.</p>
            ) : (
              <>
                {rels.map((r, i) => (
                  <div key={i} className="mb-2 flex flex-wrap items-end gap-2">
                    <select aria-label={`Relationship ${i + 1} source`} className="field w-auto" value={r.source} onChange={(e) => setRels((prev) => prev.map((x, idx) => (idx === i ? { ...x, source: e.target.value } : x)))}>
                      {factions.map((f) => (
                        <option key={f.client_ref} value={f.client_ref}>{f.name || f.client_ref}</option>
                      ))}
                    </select>
                    <select aria-label={`Relationship ${i + 1} target`} className="field w-auto" value={r.target} onChange={(e) => setRels((prev) => prev.map((x, idx) => (idx === i ? { ...x, target: e.target.value } : x)))}>
                      {factions.map((f) => (
                        <option key={f.client_ref} value={f.client_ref}>{f.name || f.client_ref}</option>
                      ))}
                    </select>
                    <input aria-label={`Relationship ${i + 1} score`} type="number" min={-100} max={100} className="field w-28" value={r.score} onChange={(e) => setRels((prev) => prev.map((x, idx) => (idx === i ? { ...x, score: num(e.target.value) } : x)))} />
                    <button type="button" className="btn-ghost" onClick={() => setRels((prev) => prev.filter((_, idx) => idx !== i))}>Remove</button>
                  </div>
                ))}
                <button
                  type="button"
                  className="btn-ghost"
                  onClick={() =>
                    setRels((prev) => [
                      ...prev,
                      { source: factions[0]?.client_ref ?? "", target: factions[1]?.client_ref ?? "", score: 0 },
                    ])
                  }
                >
                  + Add relationship
                </button>
              </>
            )}
          </div>
          <p className="text-sm text-slate-500 dark:text-slate-400">
            Default simulation rules will be applied (food +2/pop, consumption 1/pop per resource, growth 100 bps, decline 200 bps, stability −20/+5). You can edit rules per timeline later in the universe editor.
          </p>
          <label className="label" htmlFor="w-growth">Population growth (bps)</label>
          <input id="w-growth" type="number" min={0} className="field w-40" value={rules.growth_bps} onChange={(e) => setRules({ ...rules, growth_bps: num(e.target.value) })} />
        </div>
      )}

      <div className="mt-5 flex justify-between">
        <button type="button" className="btn-ghost" disabled={step === 0} onClick={() => setStep(step - 1)}>Back</button>
        {step < 2 ? (
          <button type="button" className="btn-primary" onClick={() => setStep(step + 1)}>Next</button>
        ) : (
          <button type="button" className="btn-primary" disabled={busy} onClick={() => void create()}>
            {busy ? "Creating…" : "Create universe"}
          </button>
        )}
      </div>
    </div>
  );
}

function Dashboard({ onOpen, refreshKey }: { onOpen: (id: string) => void; refreshKey: number }) {
  const [universes, setUniverses] = useState<Universe[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [showWizard, setShowWizard] = useState(false);
  const fileRef = useRef<HTMLInputElement>(null);

  const load = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const r = await api.listUniverses();
      setUniverses(r.universes);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Failed to load universes");
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load, refreshKey]);

  async function importFile(file: File) {
    setError(null);
    try {
      const text = await file.text();
      const doc: unknown = JSON.parse(text);
      await api.importUniverse(doc);
      await load();
    } catch (e) {
      setError(e instanceof Error ? e.message : "Import failed");
    }
  }

  return (
    <div>
      <div className="mb-4 flex flex-wrap items-center justify-between gap-2">
        <h1 className="text-2xl font-bold text-slate-900 dark:text-white">Your universes</h1>
        <div className="flex gap-2">
          <input ref={fileRef} type="file" accept="application/json" className="hidden" aria-label="Import universe file" onChange={(e) => { const f = e.target.files?.[0]; if (f) void importFile(f); e.target.value = ""; }} />
          <button type="button" className="btn-ghost" onClick={() => fileRef.current?.click()}>Import JSON</button>
          <button type="button" className="btn-primary" onClick={() => setShowWizard((v) => !v)}>{showWizard ? "Close wizard" : "+ New universe"}</button>
        </div>
      </div>
      <ErrorBanner message={error} />
      {showWizard && (
        <CreateWizard
          onCancel={() => setShowWizard(false)}
          onCreated={() => {
            setShowWizard(false);
            void load();
          }}
        />
      )}
      {loading ? (
        <p className="text-sm text-slate-500">Loading universes…</p>
      ) : universes.length === 0 ? (
        <div className="card text-center">
          <p className="text-slate-600 dark:text-slate-300">No universes yet. Create your first universe to start simulating alternative histories.</p>
        </div>
      ) : (
        <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
          {universes.map((u) => (
            <button key={u.id} type="button" onClick={() => onOpen(u.id)} className="card text-left transition hover:border-blue-400 focus:outline-none">
              <div className="flex items-start justify-between gap-2">
                <h2 className="font-semibold text-slate-900 dark:text-slate-100">{u.name}</h2>
                <span className="rounded-full bg-slate-200 px-2 py-0.5 text-xs dark:bg-slate-700 dark:text-slate-200">{u.role ?? "owner"}</span>
              </div>
              <p className="mt-1 line-clamp-2 text-sm text-slate-500 dark:text-slate-400">{u.description || "No description"}</p>
              <p className="mt-3 text-xs text-slate-400">
                Seed {u.seed} · {u.archived ? "Archived" : "Active"} · Updated {u.updated_at?.slice(0, 10) ?? "—"}
              </p>
            </button>
          ))}
        </div>
      )}
    </div>
  );
}

// ---------- Universe view pieces ----------

function RulesForm({ rules, onSave, disabled }: { rules: Rules; onSave: (r: Rules) => void; disabled: boolean }) {
  const [draft, setDraft] = useState<Rules>(rules);
  useEffect(() => setDraft(rules), [rules]);
  const fields: [keyof Rules, string][] = [
    ["food_production_per_pop", "Food production / pop"],
    ["food_consumption_per_pop", "Food consumption / pop"],
    ["energy_production_per_pop", "Energy production / pop"],
    ["energy_consumption_per_pop", "Energy consumption / pop"],
    ["materials_divisor", "Materials divisor (pop ÷ n)"],
    ["growth_bps", "Growth (bps)"],
    ["decline_bps", "Decline (bps)"],
    ["shortage_stability_penalty", "Shortage stability penalty"],
    ["stability_recovery", "Stability recovery"],
    ["technology_growth", "Technology growth / tick"],
  ];
  return (
    <form
      onSubmit={(e) => {
        e.preventDefault();
        onSave({ ...draft, conditional_rules: draft.conditional_rules ?? [] });
      }}
      className="grid gap-3 sm:grid-cols-2"
    >
      {fields.map(([key, label]) => (
        <div key={key}>
          <label className="label" htmlFor={`rule-${key}`}>{label}</label>
          <input
            id={`rule-${key}`}
            type="number"
            className="field"
            disabled={disabled}
            value={String(draft[key] as number)}
            onChange={(e) => setDraft({ ...draft, [key]: num(e.target.value) })}
          />
        </div>
      ))}
      <div className="sm:col-span-2">
        <button type="submit" className="btn-primary" disabled={disabled}>Save rules</button>
      </div>
    </form>
  );
}

function PredicateBuilder({
  factions,
  value,
  onChange,
}: {
  factions: Faction[];
  value: { logic: string; conditions: Condition[] };
  onChange: (p: { logic: string; conditions: Condition[] }) => void;
}) {
  const cond: Condition = value.conditions[0] ?? { field: "food", faction_id: factions[0]?.id ?? "", op: "gte", value: 0 };
  function patch(c: Partial<Condition>) {
    onChange({ logic: value.logic || "AND", conditions: [{ ...cond, ...c }] });
  }
  return (
    <div className="flex flex-wrap items-end gap-2">
      <div>
        <label className="label" htmlFor="pred-field">Field</label>
        <select id="pred-field" className="field w-auto" value={cond.field} onChange={(e) => patch({ field: e.target.value })}>
          {FIELDS.map((f) => (
            <option key={f} value={f}>{f}</option>
          ))}
        </select>
      </div>
      {cond.field !== "tick" && (
        <div>
          <label className="label" htmlFor="pred-faction">Faction</label>
          <select id="pred-faction" className="field w-auto" value={cond.faction_id ?? ""} onChange={(e) => patch({ faction_id: e.target.value })}>
            {factions.map((f) => (
              <option key={f.id} value={f.id}>{f.name}</option>
            ))}
          </select>
        </div>
      )}
      {cond.field === "relationship" && (
        <div>
          <label className="label" htmlFor="pred-target">Target faction</label>
          <select id="pred-target" className="field w-auto" value={cond.target_faction_id ?? ""} onChange={(e) => patch({ target_faction_id: e.target.value })}>
            {factions.map((f) => (
              <option key={f.id} value={f.id}>{f.name}</option>
            ))}
          </select>
        </div>
      )}
      <div>
        <label className="label" htmlFor="pred-op">Operator</label>
        <select id="pred-op" className="field w-auto" value={cond.op} onChange={(e) => patch({ op: e.target.value })}>
          {OPS.map((o) => (
            <option key={o} value={o}>{o}</option>
          ))}
        </select>
      </div>
      <div>
        <label className="label" htmlFor="pred-value">Value</label>
        <input id="pred-value" type="number" className="field w-28" value={cond.value ?? 0} onChange={(e) => patch({ value: num(e.target.value) })} />
      </div>
    </div>
  );
}

type Tab = "overview" | "timelines" | "factions" | "rules-events" | "inspector" | "compare" | "data";

function UniverseView({ universeId, onBack }: { universeId: string; onBack: () => void }) {
  const [universe, setUniverse] = useState<Universe | null>(null);
  const [factions, setFactions] = useState<Faction[]>([]);
  const [relationships, setRelationships] = useState<Relationship[]>([]);
  const [timelines, setTimelines] = useState<Timeline[]>([]);
  const [tab, setTab] = useState<Tab>("timelines");
  const [selectedTimelineId, setSelectedTimelineId] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [confirmDeleteUniverse, setConfirmDeleteUniverse] = useState(false);
  const [metaName, setMetaName] = useState("");
  const [metaDesc, setMetaDesc] = useState("");
  const [metaSeed, setMetaSeed] = useState(1);

  const isOwner = universe?.role !== "reader";

  const loadAll = useCallback(async () => {
    try {
      const [u, f, r, t] = await Promise.all([
        api.getUniverse(universeId),
        api.listFactions(universeId),
        api.listRelationships(universeId),
        api.listTimelines(universeId),
      ]);
      setUniverse(u);
      setMetaName(u.name);
      setMetaDesc(u.description);
      setMetaSeed(u.seed);
      setFactions(f.factions);
      setRelationships(r.relationships);
      setTimelines(t.timelines);
      setSelectedTimelineId((prev) => prev ?? t.timelines[0]?.id ?? null);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Failed to load universe");
    }
  }, [universeId]);

  useEffect(() => {
    void loadAll();
  }, [loadAll]);

  const selected = timelines.find((t) => t.id === selectedTimelineId) ?? timelines[0] ?? null;

  async function run(action: () => Promise<void>) {
    setError(null);
    try {
      await action();
      await loadAll();
    } catch (e) {
      setError(e instanceof Error ? e.message : "Action failed");
    }
  }

  const tabs: [Tab, string][] = [
    ["overview", "Overview"],
    ["timelines", "Timelines & Simulation"],
    ["factions", "Factions"],
    ["rules-events", "Rules & Events"],
    ["inspector", "Inspector"],
    ["compare", "Compare"],
    ["data", "Sharing & Data"],
  ];

  if (!universe) {
    return (
      <div>
        <button type="button" className="btn-ghost mb-4" onClick={onBack}>← Dashboard</button>
        <ErrorBanner message={error} />
        <p className="text-sm text-slate-500">Loading universe…</p>
      </div>
    );
  }

  return (
    <div>
      <button type="button" className="btn-ghost mb-3" onClick={onBack}>← Dashboard</button>
      <div className="mb-4 flex flex-wrap items-start justify-between gap-2">
        <div>
          <h1 className="text-2xl font-bold text-slate-900 dark:text-white">{universe.name}</h1>
          <p className="text-sm text-slate-500 dark:text-slate-400">
            {universe.description || "No description"} · role: {universe.role ?? "owner"} · seed {universe.seed}
            {universe.archived ? " · archived" : ""}
          </p>
        </div>
        {isOwner && (
          <div className="flex flex-wrap gap-2">
            <button
              type="button"
              className="btn-ghost"
              onClick={() => void run(async () => { await api.updateUniverse(universe.id, { archived: !universe.archived }); })}
            >
              {universe.archived ? "Restore" : "Archive"}
            </button>
            <button
              type="button"
              className="btn-ghost"
              onClick={() =>
                void run(async () => {
                  const r = await api.duplicateUniverse(universe.id);
                  onBack();
                  void r;
                })
              }
            >
              Duplicate
            </button>
            <button type="button" className="btn-danger" onClick={() => setConfirmDeleteUniverse(true)}>Delete</button>
          </div>
        )}
      </div>
      <ErrorBanner message={error} />
      {confirmDeleteUniverse && (
        <ConfirmDialog
          title="Delete universe?"
          body={`This permanently deletes "${universe.name}" and all of its timelines, snapshots and events. This cannot be undone.`}
          confirmLabel="Delete universe"
          onCancel={() => setConfirmDeleteUniverse(false)}
          onConfirm={() =>
            void run(async () => {
              await api.deleteUniverse(universe.id);
              setConfirmDeleteUniverse(false);
              onBack();
            })
          }
        />
      )}

      <div className="mb-4 flex flex-wrap gap-1" role="tablist" aria-label="Universe sections">
        {tabs.map(([id, label]) => (
          <button
            key={id}
            type="button"
            role="tab"
            aria-selected={tab === id}
            className={tab === id ? "btn-primary" : "btn-ghost"}
            onClick={() => setTab(id)}
          >
            {label}
          </button>
        ))}
      </div>

      {tab === "overview" && (
        <div className="card">
          <h2 className="mb-3 font-semibold text-slate-900 dark:text-slate-100">Metadata</h2>
          {isOwner ? (
            <form
              className="grid gap-3 sm:grid-cols-2"
              onSubmit={(e) => {
                e.preventDefault();
                void run(async () => { await api.updateUniverse(universe.id, { name: metaName, description: metaDesc, seed: metaSeed }); });
              }}
            >
              <div>
                <label className="label" htmlFor="meta-name">Name</label>
                <input id="meta-name" className="field" value={metaName} onChange={(e) => setMetaName(e.target.value)} />
              </div>
              <div>
                <label className="label" htmlFor="meta-seed">Seed</label>
                <input id="meta-seed" type="number" className="field" value={metaSeed} onChange={(e) => setMetaSeed(num(e.target.value))} />
              </div>
              <div className="sm:col-span-2">
                <label className="label" htmlFor="meta-desc">Description</label>
                <textarea id="meta-desc" className="field" rows={3} value={metaDesc} onChange={(e) => setMetaDesc(e.target.value)} />
              </div>
              <div className="sm:col-span-2"><button type="submit" className="btn-primary">Save</button></div>
            </form>
          ) : (
            <p className="text-sm text-slate-500">Read-only shared universe. Metadata can only be edited by the owner.</p>
          )}
          <dl className="mt-4 grid grid-cols-2 gap-2 text-sm sm:grid-cols-4">
            <div><dt className="font-semibold text-slate-500">Factions</dt><dd className="dark:text-slate-200">{factions.length}</dd></div>
            <div><dt className="font-semibold text-slate-500">Timelines</dt><dd className="dark:text-slate-200">{timelines.length}</dd></div>
            <div><dt className="font-semibold text-slate-500">Latest tick</dt><dd className="dark:text-slate-200">{Math.max(0, ...timelines.map((t) => t.current_tick))}</dd></div>
            <div><dt className="font-semibold text-slate-500">Schema</dt><dd className="dark:text-slate-200">v{universe.schema_version}</dd></div>
          </dl>
        </div>
      )}

      {tab === "timelines" && (
        <TimelinesTab
          timelines={timelines}
          selected={selected}
          onSelect={setSelectedTimelineId}
          isOwner={isOwner}
          onChanged={() => void loadAll()}
          onError={setError}
          universeId={universe.id}
        />
      )}

      {tab === "factions" && (
        <FactionsTab
          universeId={universe.id}
          factions={factions}
          relationships={relationships}
          isOwner={isOwner}
          onChanged={() => void loadAll()}
          onError={setError}
        />
      )}

      {tab === "rules-events" && selected && (
        <RulesEventsTab
          timeline={selected}
          timelines={timelines}
          factions={factions}
          isOwner={isOwner}
          onChanged={() => void loadAll()}
          onError={setError}
          onSelectTimeline={setSelectedTimelineId}
        />
      )}

      {tab === "inspector" && selected && (
        <InspectorTab timeline={selected} factions={factions} isOwner={isOwner} onError={setError} />
      )}

      {tab === "compare" && timelines.length >= 1 && (
        <CompareTab timelines={timelines} factions={factions} onError={setError} />
      )}

      {tab === "data" && (
        <DataTab universe={universe} isOwner={isOwner} onError={setError} onImported={() => void loadAll()} />
      )}
    </div>
  );
}

// ---------- Timelines tab (graph + simulate + fork) ----------

function TimelinesTab({
  timelines,
  selected,
  onSelect,
  isOwner,
  onChanged,
  onError,
  universeId,
}: {
  timelines: Timeline[];
  selected: Timeline | null;
  onSelect: (id: string) => void;
  isOwner: boolean;
  onChanged: () => void;
  onError: (m: string | null) => void;
  universeId: string;
}) {
  const [ticks, setTicks] = useState(10);
  const [job, setJob] = useState<Job | null>(null);
  const [forkName, setForkName] = useState("");
  const [forkTick, setForkTick] = useState(0);
  const [snapTicks, setSnapTicks] = useState<number[]>([]);
  const [rename, setRename] = useState("");
  const [confirmDelete, setConfirmDelete] = useState(false);
  const [newTimelineName, setNewTimelineName] = useState("");

  useEffect(() => {
    if (!selected) return;
    setRename(selected.name);
    setTicks(10);
    let cancelled = false;
    api
      .listSnapshots(selected.id)
      .then((r) => {
        if (cancelled) return;
        setSnapTicks(r.snapshots.map((s) => s.tick));
        setForkTick(selected.current_tick);
      })
      .catch(() => undefined);
    return () => {
      cancelled = true;
    };
  }, [selected?.id, selected?.current_tick]); // eslint-disable-line react-hooks/exhaustive-deps

  // SSE + polling for active job
  useEffect(() => {
    if (!job || job.status === "completed" || job.status === "failed" || job.status === "cancelled") return;
    const es = new EventSource(`/api/v1/jobs/${job.id}/stream`);
    es.onmessage = (ev) => {
      try {
        const data = JSON.parse(ev.data as string) as Job & { current_tick?: number };
        setJob((prev) => (prev ? { ...prev, status: data.status, completed_ticks: data.completed_ticks, requested_ticks: data.requested_ticks, error: data.error } : prev));
        if (data.status === "completed" || data.status === "failed" || data.status === "cancelled") {
          es.close();
          onChanged();
        }
      } catch {
        /* ignore malformed frames */
      }
    };
    const poll = window.setInterval(async () => {
      try {
        const j = await api.getJob(job.id);
        setJob(j);
        if (j.status === "completed" || j.status === "failed" || j.status === "cancelled") {
          window.clearInterval(poll);
          es.close();
          onChanged();
        }
      } catch {
        /* keep polling */
      }
    }, 700);
    return () => {
      es.close();
      window.clearInterval(poll);
    };
  }, [job?.id]); // eslint-disable-line react-hooks/exhaustive-deps

  const nodes = useMemo<Node[]>(() => {
    const byParent = new Map<string | null, Timeline[]>();
    for (const t of timelines) {
      const arr = byParent.get(t.parent_id) ?? [];
      arr.push(t);
      byParent.set(t.parent_id, arr);
    }
    const depth = new Map<string, number>();
    const order: Timeline[] = [];
    const queue: [Timeline, number][] = timelines.filter((t) => t.parent_id === null).map((t) => [t, 0]);
    const siblingIdx = new Map<string, number>();
    const yOf = new Map<string, number>();
    let yCounter = 0;
    while (queue.length) {
      const [t, d] = queue.shift() as [Timeline, number];
      depth.set(t.id, d);
      const sibs = byParent.get(t.parent_id) ?? [];
      const idx = siblingIdx.get(t.parent_id ?? "root") ?? 0;
      siblingIdx.set(t.parent_id ?? "root", idx + 1);
      void sibs;
      yOf.set(t.id, yCounter * 110 + 20);
      yCounter += 1;
      order.push(t);
      for (const child of byParent.get(t.id) ?? []) queue.push([child, d + 1]);
    }
    for (const t of timelines) {
      if (!yOf.has(t.id)) {
        yOf.set(t.id, yCounter * 110 + 20);
        yCounter += 1;
        depth.set(t.id, 0);
      }
    }
    return timelines.map((t) => ({
      id: t.id,
      position: { x: (depth.get(t.id) ?? 0) * 280 + 20, y: yOf.get(t.id) ?? 20 },
      data: { label: `${t.name}\ntick ${t.current_tick}${t.status === "archived" ? " (archived)" : ""}` },
      style: {
        background: t.id === selected?.id ? "#dbeafe" : "#fff",
        border: "1px solid #2563eb",
        borderRadius: 10,
        padding: 10,
        fontSize: 12,
        whiteSpace: "pre-line" as const,
        color: "#0f172a",
      },
    }));
  }, [timelines, selected?.id]);

  const edges = useMemo<Edge[]>(
    () =>
      timelines
        .filter((t) => t.parent_id)
        .map((t) => ({
          id: `${t.parent_id}-${t.id}`,
          source: t.parent_id as string,
          target: t.id,
          label: `fork @${t.fork_tick}`,
          type: "smoothstep",
        })),
    [timelines],
  );

  async function simulate() {
    if (!selected) return;
    onError(null);
    try {
      const j = await api.simulate(selected.id, ticks);
      setJob(j);
    } catch (e) {
      onError(e instanceof Error ? e.message : "Failed to start simulation");
    }
  }

  async function fork() {
    if (!selected || !forkName.trim()) {
      onError("Fork name is required.");
      return;
    }
    onError(null);
    try {
      const child = await api.forkTimeline(selected.id, forkName.trim(), forkTick);
      onChanged();
      onSelect(child.id);
    } catch (e) {
      onError(e instanceof Error ? e.message : "Fork failed");
    }
  }

  const progress = job && job.requested_ticks > 0 ? Math.round((job.completed_ticks / job.requested_ticks) * 100) : 0;

  return (
    <div className="space-y-4">
      <div className="card">
        <h2 className="mb-2 font-semibold text-slate-900 dark:text-slate-100">Timeline graph</h2>
        <p className="mb-2 text-sm text-slate-500">Click a node to select a timeline. Edge labels show the fork tick.</p>
        <div style={{ height: 320 }} className="rounded-lg border border-slate-200 dark:border-slate-700">
          <ReactFlow nodes={nodes} edges={edges} onNodeClick={(_, n) => onSelect(n.id)} fitView>
            <Background />
            <Controls />
          </ReactFlow>
        </div>
        <div className="mt-3 flex flex-wrap gap-2" aria-label="Timeline list">
          {timelines.map((t) => (
            <button key={t.id} type="button" className={t.id === selected?.id ? "btn-primary" : "btn-ghost"} onClick={() => onSelect(t.id)}>
              {t.name} · tick {t.current_tick}
            </button>
          ))}
        </div>
      </div>

      {selected && (
        <div className="grid gap-4 lg:grid-cols-2">
          <div className="card">
            <h3 className="mb-2 font-semibold text-slate-900 dark:text-slate-100">Simulation control — {selected.name}</h3>
            <p className="mb-3 text-sm text-slate-500">
              Current tick {selected.current_tick}
              {selected.parent_id ? ` · forked at tick ${selected.fork_tick}` : " · root timeline"} · status {selected.status}
            </p>
            {isOwner && (
              <>
                <div className="mb-3 flex flex-wrap items-end gap-2">
                  <div>
                    <label className="label" htmlFor="sim-ticks">Ticks to run (1–1000)</label>
                    <input id="sim-ticks" type="number" min={1} max={1000} className="field w-32" value={ticks} onChange={(e) => setTicks(num(e.target.value))} />
                  </div>
                  <button type="button" className="btn-primary" onClick={() => void simulate()} disabled={job?.status === "queued" || job?.status === "running"}>
                    Run simulation
                  </button>
                  <button
                    type="button"
                    className="btn-ghost"
                    onClick={() => void api.simulate(selected.id, 1).then(setJob).catch((e: unknown) => onError(e instanceof Error ? e.message : "Failed"))}
                  >
                    Single tick
                  </button>
                </div>
                {job && (
                  <div className="mb-3">
                    <div className="mb-1 flex justify-between text-sm text-slate-600 dark:text-slate-300">
                      <span>Job {job.id.slice(0, 8)}… — {job.status}</span>
                      <span>{job.completed_ticks}/{job.requested_ticks} ticks ({progress}%)</span>
                    </div>
                    <div className="h-3 overflow-hidden rounded-full bg-slate-200 dark:bg-slate-700" role="progressbar" aria-valuenow={progress} aria-valuemin={0} aria-valuemax={100}>
                      <div className="h-full bg-blue-600 transition-all" style={{ width: `${progress}%` }} />
                    </div>
                    {job.error && <p className="mt-1 text-sm text-red-600">{job.error}</p>}
                    {(job.status === "queued" || job.status === "running") && (
                      <button
                        type="button"
                        className="btn-ghost mt-2"
                        onClick={() => void api.cancelJob(job.id).then(setJob).catch(() => undefined)}
                      >
                        Cancel job
                      </button>
                    )}
                  </div>
                )}
                <div className="mt-4 flex flex-wrap items-end gap-2">
                  <div>
                    <label className="label" htmlFor="tl-rename">Rename timeline</label>
                    <input id="tl-rename" className="field" value={rename} onChange={(e) => setRename(e.target.value)} />
                  </div>
                  <button
                    type="button"
                    className="btn-ghost"
                    onClick={() =>
                      void api.updateTimeline(selected.id, { name: rename.trim() }).then(onChanged).catch((e: unknown) => onError(e instanceof Error ? e.message : "Rename failed"))
                    }
                  >
                    Save name
                  </button>
                  <button
                    type="button"
                    className="btn-ghost"
                    onClick={() =>
                      void api.updateTimeline(selected.id, { status: selected.status === "archived" ? "active" : "archived" }).then(onChanged).catch(() => undefined)
                    }
                  >
                    {selected.status === "archived" ? "Restore timeline" : "Archive timeline"}
                  </button>
                  <button type="button" className="btn-danger" onClick={() => setConfirmDelete(true)}>Delete timeline</button>
                </div>
                {confirmDelete && (
                  <ConfirmDialog
                    title="Delete timeline?"
                    body={`Delete "${selected.name}"? Child timelines must be deleted first; the last timeline of a universe cannot be deleted.`}
                    confirmLabel="Delete timeline"
                    onCancel={() => setConfirmDelete(false)}
                    onConfirm={() =>
                      void api
                        .deleteTimeline(selected.id)
                        .then(() => {
                          setConfirmDelete(false);
                          onChanged();
                        })
                        .catch((e: unknown) => {
                          setConfirmDelete(false);
                          onError(e instanceof Error ? e.message : "Delete failed");
                        })
                    }
                  />
                )}
              </>
            )}
            {!isOwner && <p className="text-sm text-slate-500">Read-only access: simulation controls are disabled.</p>}
          </div>

          <div className="space-y-4">
            <div className="card">
              <h3 className="mb-2 font-semibold text-slate-900 dark:text-slate-100">Branch timeline</h3>
              {isOwner ? (
                <div className="flex flex-wrap items-end gap-2">
                  <div>
                    <label className="label" htmlFor="fork-name">New timeline name</label>
                    <input id="fork-name" className="field" value={forkName} onChange={(e) => setForkName(e.target.value)} placeholder="Cooperative future" />
                  </div>
                  <div>
                    <label className="label" htmlFor="fork-tick">Fork tick</label>
                    <select id="fork-tick" className="field" value={forkTick} onChange={(e) => setForkTick(num(e.target.value))}>
                      {(snapTicks.length ? snapTicks : [selected.current_tick]).map((t) => (
                        <option key={t} value={t}>Tick {t}</option>
                      ))}
                    </select>
                  </div>
                  <button type="button" className="btn-primary" onClick={() => void fork()}>Fork</button>
                </div>
              ) : (
                <p className="text-sm text-slate-500">Read-only access: branching is disabled.</p>
              )}
              <p className="mt-2 text-xs text-slate-400">The child inherits the exact committed state at the fork tick, plus copies of event definitions and rules (editing them on the child does not affect the parent).</p>
            </div>
            {isOwner && (
              <div className="card">
                <h3 className="mb-2 font-semibold text-slate-900 dark:text-slate-100">New independent timeline</h3>
                <div className="flex flex-wrap items-end gap-2">
                  <div>
                    <label className="label" htmlFor="new-tl-name">Name</label>
                    <input id="new-tl-name" className="field" value={newTimelineName} onChange={(e) => setNewTimelineName(e.target.value)} />
                  </div>
                  <button
                    type="button"
                    className="btn-ghost"
                    onClick={() =>
                      void api
                        .createTimeline(universeId, { name: newTimelineName.trim() || "Timeline" })
                        .then(onChanged)
                        .catch((e: unknown) => onError(e instanceof Error ? e.message : "Creation failed"))
                    }
                  >
                    Create at tick 0
                  </button>
                </div>
              </div>
            )}
          </div>
        </div>
      )}
    </div>
  );
}

// ---------- Factions tab ----------

function FactionsTab({
  universeId,
  factions,
  relationships,
  isOwner,
  onChanged,
  onError,
}: {
  universeId: string;
  factions: Faction[];
  relationships: Relationship[];
  isOwner: boolean;
  onChanged: () => void;
  onError: (m: string | null) => void;
}) {
  const blank = (): Partial<Faction> => ({
    name: "",
    description: "",
    population: 100,
    food: 100,
    energy: 100,
    materials: 100,
    technology: 10,
    stability: 500,
    production_modifier_bps: 10000,
    consumption_modifier_bps: 10000,
  });
  const [draft, setDraft] = useState<Partial<Faction>>(blank());
  const [editingId, setEditingId] = useState<string | null>(null);
  const [relSource, setRelSource] = useState("");
  const [relTarget, setRelTarget] = useState("");
  const [relScore, setRelScore] = useState(0);

  const nameOf = (id: string) => factions.find((f) => f.id === id)?.name ?? id.slice(0, 8);

  async function saveFaction(e: React.FormEvent) {
    e.preventDefault();
    onError(null);
    try {
      if (editingId) await api.updateFaction(universeId, editingId, draft);
      else await api.createFaction(universeId, draft);
      setDraft(blank());
      setEditingId(null);
      onChanged();
    } catch (err) {
      onError(err instanceof Error ? err.message : "Save failed");
    }
  }

  return (
    <div className="space-y-4">
      <div className="card overflow-x-auto">
        <h2 className="mb-2 font-semibold text-slate-900 dark:text-slate-100">Factions (initial-state definitions)</h2>
        <p className="mb-2 text-xs text-slate-400">Edits apply to the root timeline while it is still at tick 0 and to newly created timelines; committed snapshots are immutable history.</p>
        {factions.length === 0 ? (
          <p className="text-sm text-slate-500">No factions yet.</p>
        ) : (
          <table className="w-full min-w-[720px]">
            <thead>
              <tr>
                <th className="th">Name</th><th className="th">Pop</th><th className="th">Food</th><th className="th">Energy</th><th className="th">Materials</th><th className="th">Tech</th><th className="th">Stability</th><th className="th">Prod mod</th><th className="th">Cons mod</th>{isOwner && <th className="th">Actions</th>}
              </tr>
            </thead>
            <tbody>
              {factions.map((f) => (
                <tr key={f.id} className="border-t border-slate-100 dark:border-slate-800">
                  <td className="td font-medium dark:text-slate-100">{f.name}</td>
                  <td className="td dark:text-slate-200">{f.population}</td>
                  <td className="td dark:text-slate-200">{f.food}</td>
                  <td className="td dark:text-slate-200">{f.energy}</td>
                  <td className="td dark:text-slate-200">{f.materials}</td>
                  <td className="td dark:text-slate-200">{f.technology}</td>
                  <td className="td dark:text-slate-200">{f.stability}</td>
                  <td className="td dark:text-slate-200">{f.production_modifier_bps}</td>
                  <td className="td dark:text-slate-200">{f.consumption_modifier_bps}</td>
                  {isOwner && (
                    <td className="td">
                      <button
                        type="button"
                        className="btn-ghost mr-1"
                        onClick={() => {
                          setEditingId(f.id);
                          setDraft({ ...f });
                        }}
                      >
                        Edit
                      </button>
                      <button
                        type="button"
                        className="btn-ghost"
                        onClick={() => void api.deleteFaction(universeId, f.id).then(onChanged).catch((e: unknown) => onError(e instanceof Error ? e.message : "Delete failed"))}
                      >
                        Delete
                      </button>
                    </td>
                  )}
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>

      {isOwner && (
        <form className="card" onSubmit={saveFaction}>
          <h3 className="mb-3 font-semibold text-slate-900 dark:text-slate-100">{editingId ? "Edit faction" : "Add faction"}</h3>
          <div className="grid gap-3 sm:grid-cols-4">
            <div className="sm:col-span-2">
              <label className="label" htmlFor="f-name">Name</label>
              <input id="f-name" className="field" required value={draft.name ?? ""} onChange={(e) => setDraft({ ...draft, name: e.target.value })} />
            </div>
            <div className="sm:col-span-2">
              <label className="label" htmlFor="f-desc">Description</label>
              <input id="f-desc" className="field" value={draft.description ?? ""} onChange={(e) => setDraft({ ...draft, description: e.target.value })} />
            </div>
            {(
              [
                ["population", "Population"],
                ["food", "Food"],
                ["energy", "Energy"],
                ["materials", "Materials"],
                ["technology", "Technology"],
                ["stability", "Stability"],
                ["production_modifier_bps", "Production modifier (bps)"],
                ["consumption_modifier_bps", "Consumption modifier (bps)"],
              ] as [keyof Faction, string][]
            ).map(([key, label]) => (
              <div key={key}>
                <label className="label" htmlFor={`f-${key}`}>{label}</label>
                <input id={`f-${key}`} type="number" min={0} className="field" value={String(draft[key] ?? 0)} onChange={(e) => setDraft({ ...draft, [key]: num(e.target.value) } as Partial<Faction>)} />
              </div>
            ))}
          </div>
          <div className="mt-3 flex gap-2">
            <button type="submit" className="btn-primary">{editingId ? "Save changes" : "Add faction"}</button>
            {editingId && (
              <button type="button" className="btn-ghost" onClick={() => { setEditingId(null); setDraft(blank()); }}>Cancel edit</button>
            )}
          </div>
        </form>
      )}

      <div className="card">
        <h3 className="mb-2 font-semibold text-slate-900 dark:text-slate-100">Diplomatic relationships</h3>
        {relationships.length === 0 ? (
          <p className="text-sm text-slate-500">No relationships defined.</p>
        ) : (
          <ul className="space-y-1">
            {relationships.map((r) => (
              <li key={r.id} className="flex flex-wrap items-center gap-2 text-sm dark:text-slate-200">
                <span>{nameOf(r.source_faction_id)} → {nameOf(r.target_faction_id)}</span>
                <span className="rounded-full bg-slate-200 px-2 py-0.5 text-xs dark:bg-slate-700">{r.score} · {r.status}</span>
                {isOwner && (
                  <button type="button" className="btn-ghost" onClick={() => void api.deleteRelationship(universeId, r.id).then(onChanged).catch(() => undefined)}>
                    Remove
                  </button>
                )}
              </li>
            ))}
          </ul>
        )}
        {isOwner && factions.length >= 2 && (
          <form
            className="mt-3 flex flex-wrap items-end gap-2"
            onSubmit={(e) => {
              e.preventDefault();
              void api
                .createRelationship(universeId, { source_faction_id: relSource || factions[0].id, target_faction_id: relTarget || factions[1].id, score: relScore })
                .then(onChanged)
                .catch((err: unknown) => onError(err instanceof Error ? err.message : "Failed"));
            }}
          >
            <div>
              <label className="label" htmlFor="rel-src">Source</label>
              <select id="rel-src" className="field" value={relSource} onChange={(e) => setRelSource(e.target.value)}>
                <option value="">Select…</option>
                {factions.map((f) => <option key={f.id} value={f.id}>{f.name}</option>)}
              </select>
            </div>
            <div>
              <label className="label" htmlFor="rel-dst">Target</label>
              <select id="rel-dst" className="field" value={relTarget} onChange={(e) => setRelTarget(e.target.value)}>
                <option value="">Select…</option>
                {factions.map((f) => <option key={f.id} value={f.id}>{f.name}</option>)}
              </select>
            </div>
            <div>
              <label className="label" htmlFor="rel-score">Score (−100…100)</label>
              <input id="rel-score" type="number" min={-100} max={100} className="field w-32" value={relScore} onChange={(e) => setRelScore(num(e.target.value))} />
            </div>
            <button type="submit" className="btn-primary">Add relationship</button>
          </form>
        )}
      </div>
    </div>
  );
}

// ---------- Rules & events tab ----------

function RulesEventsTab({
  timeline,
  timelines,
  factions,
  isOwner,
  onChanged,
  onError,
  onSelectTimeline,
}: {
  timeline: Timeline;
  timelines: Timeline[];
  factions: Faction[];
  isOwner: boolean;
  onChanged: () => void;
  onError: (m: string | null) => void;
  onSelectTimeline: (id: string) => void;
}) {
  const [events, setEvents] = useState<SimEvent[]>([]);
  const [evName, setEvName] = useState("");
  const [evKind, setEvKind] = useState<"scheduled" | "conditional">("scheduled");
  const [evTick, setEvTick] = useState(1);
  const [evPriority, setEvPriority] = useState(0);
  const [evPredicate, setEvPredicate] = useState<{ logic: string; conditions: Condition[] }>({
    logic: "AND",
    conditions: [{ field: "food", faction_id: "", op: "lt", value: 10 }],
  });
  const [evEffects, setEvEffects] = useState<{ field: string; faction_id: string; target_faction_id: string; delta: number }[]>([
    { field: "food", faction_id: "", target_faction_id: "", delta: 0 },
  ]);
  const [crField, setCrField] = useState("population");
  const [crFaction, setCrFaction] = useState("");
  const [crOp, setCrOp] = useState("gte");
  const [crValue, setCrValue] = useState(0);
  const [crRate, setCrRate] = useState<string>("food_production_per_pop");
  const [crDelta, setCrDelta] = useState(0);
  const [crPriority, setCrPriority] = useState(1);

  useEffect(() => {
    let cancelled = false;
    api
      .listEvents(timeline.id)
      .then((r) => {
        if (!cancelled) setEvents(r.events);
      })
      .catch(() => undefined);
    return () => {
      cancelled = true;
    };
  }, [timeline.id, timeline.current_tick]);

  const nameOf = (id?: string) => factions.find((f) => f.id === id)?.name ?? id ?? "";

  async function saveRules(rules: Rules) {
    onError(null);
    try {
      await api.updateTimeline(timeline.id, { rules });
      onChanged();
    } catch (e) {
      onError(e instanceof Error ? e.message : "Failed to save rules");
    }
  }

  async function createEvent(e: React.FormEvent) {
    e.preventDefault();
    onError(null);
    const effects = evEffects.map((x) => ({
      field: x.field,
      faction_id: x.faction_id || factions[0]?.id || "",
      ...(x.field === "relationship" ? { target_faction_id: x.target_faction_id || factions[1]?.id || "" } : {}),
      delta: x.delta,
    }));
    try {
      await api.createEvent(timeline.id, {
        name: evName.trim(),
        description: "",
        kind: evKind,
        priority: evPriority,
        enabled: true,
        trigger:
          evKind === "scheduled"
            ? { tick: evTick }
            : {
                predicate: {
                  logic: "AND",
                  conditions: evPredicate.conditions.map((c) => ({
                    ...c,
                    faction_id: c.field === "tick" ? undefined : c.faction_id || factions[0]?.id || "",
                  })),
                },
              },
        effects,
      });
      setEvName("");
      const r = await api.listEvents(timeline.id);
      setEvents(r.events);
      onChanged();
    } catch (err) {
      onError(err instanceof Error ? err.message : "Failed to create event");
    }
  }

  async function addConditionalRule() {
    onError(null);
    const rule = {
      id: `cr-${Date.now()}`,
      priority: crPriority,
      predicate: {
        logic: "AND",
        conditions: [
          {
            field: crField,
            faction_id: crField === "tick" ? "" : crFaction || factions[0]?.id || "",
            op: crOp,
            value: crValue,
          },
        ],
      },
      effects: [{ field: crRate, delta: crDelta }],
    };
    try {
      await api.updateTimeline(timeline.id, {
        rules: { ...timeline.rules, conditional_rules: [...(timeline.rules.conditional_rules ?? []), rule] },
      });
      onChanged();
    } catch (e) {
      onError(e instanceof Error ? e.message : "Failed to add conditional rule");
    }
  }

  const conditionalRules = timeline.rules.conditional_rules ?? [];

  return (
    <div className="space-y-4">
      <div className="card">
        <div className="mb-3 flex flex-wrap items-end gap-2">
          <div>
            <label className="label" htmlFor="re-timeline">Timeline</label>
            <select id="re-timeline" className="field" value={timeline.id} onChange={(e) => onSelectTimeline(e.target.value)}>
              {timelines.map((t) => (
                <option key={t.id} value={t.id}>{t.name} (tick {t.current_tick})</option>
              ))}
            </select>
          </div>
        </div>
        <h3 className="mb-2 font-semibold text-slate-900 dark:text-slate-100">Base rules — {timeline.name}</h3>
        <RulesForm rules={timeline.rules} onSave={(r) => void saveRules(r)} disabled={!isOwner} />

        <h4 className="mb-2 mt-5 font-semibold text-slate-800 dark:text-slate-100">Conditional rules</h4>
        {conditionalRules.length === 0 ? (
          <p className="text-sm text-slate-500">None defined. Conditional rules adjust effective rates for a tick when their predicate holds at the start of the production phase.</p>
        ) : (
          <ul className="space-y-1 text-sm dark:text-slate-200">
            {conditionalRules.map((cr) => (
              <li key={cr.id} className="flex flex-wrap items-center gap-2">
                <code className="rounded bg-slate-200 px-1 dark:bg-slate-700">{cr.id}</code>
                <span>priority {cr.priority}: {cr.predicate.conditions.map((c) => `${c.field} ${c.op} ${c.value}`).join(", ")} → {cr.effects.map((ef) => `${ef.field} ${ef.delta >= 0 ? "+" : ""}${ef.delta}`).join(", ")}</span>
                {isOwner && (
                  <button
                    type="button"
                    className="btn-ghost"
                    onClick={() =>
                      void api
                        .updateTimeline(timeline.id, {
                          rules: { ...timeline.rules, conditional_rules: conditionalRules.filter((x) => x.id !== cr.id) },
                        })
                        .then(onChanged)
                        .catch(() => undefined)
                    }
                  >
                    Remove
                  </button>
                )}
              </li>
            ))}
          </ul>
        )}
        {isOwner && (
          <div className="mt-3 flex flex-wrap items-end gap-2">
            <div>
              <label className="label" htmlFor="cr-field">Field</label>
              <select id="cr-field" className="field" value={crField} onChange={(e) => setCrField(e.target.value)}>
                {FIELDS.map((f) => <option key={f} value={f}>{f}</option>)}
              </select>
            </div>
            {crField !== "tick" && (
              <div>
                <label className="label" htmlFor="cr-faction">Faction</label>
                <select id="cr-faction" className="field" value={crFaction} onChange={(e) => setCrFaction(e.target.value)}>
                  <option value="">Select…</option>
                  {factions.map((f) => <option key={f.id} value={f.id}>{f.name}</option>)}
                </select>
              </div>
            )}
            <div>
              <label className="label" htmlFor="cr-op">Operator</label>
              <select id="cr-op" className="field" value={crOp} onChange={(e) => setCrOp(e.target.value)}>
                {OPS.map((o) => <option key={o} value={o}>{o}</option>)}
              </select>
            </div>
            <div>
              <label className="label" htmlFor="cr-value">Value</label>
              <input id="cr-value" type="number" className="field w-28" value={crValue} onChange={(e) => setCrValue(num(e.target.value))} />
            </div>
            <div>
              <label className="label" htmlFor="cr-rate">Rate effect</label>
              <select id="cr-rate" className="field" value={crRate} onChange={(e) => setCrRate(e.target.value)}>
                {RATE_FIELDS.map((f) => <option key={f} value={f}>{f}</option>)}
              </select>
            </div>
            <div>
              <label className="label" htmlFor="cr-delta">Delta</label>
              <input id="cr-delta" type="number" className="field w-28" value={crDelta} onChange={(e) => setCrDelta(num(e.target.value))} />
            </div>
            <div>
              <label className="label" htmlFor="cr-pri">Priority</label>
              <input id="cr-pri" type="number" className="field w-24" value={crPriority} onChange={(e) => setCrPriority(num(e.target.value))} />
            </div>
            <button type="button" className="btn-primary" onClick={() => void addConditionalRule()}>Add conditional rule</button>
          </div>
        )}
      </div>

      <div className="card">
        <h3 className="mb-2 font-semibold text-slate-900 dark:text-slate-100">Events — {timeline.name}</h3>
        {events.length === 0 ? (
          <p className="text-sm text-slate-500">No events defined for this timeline yet.</p>
        ) : (
          <ul className="space-y-2">
            {events.map((ev) => (
              <li key={ev.id} className="rounded-lg border border-slate-200 p-3 dark:border-slate-700">
                <div className="flex flex-wrap items-center gap-2">
                  <span className="font-medium dark:text-slate-100">{ev.name}</span>
                  <span className="rounded-full bg-slate-200 px-2 py-0.5 text-xs dark:bg-slate-700 dark:text-slate-200">{ev.kind}</span>
                  <span className="text-xs text-slate-400">
                    {ev.kind === "scheduled" ? `tick ${ev.trigger.tick}` : `when ${ev.trigger.predicate?.conditions.map((c) => `${c.field} ${c.op} ${c.value}`).join(", ")}`}
                  </span>
                  <span className="text-xs text-slate-400">
                    executed: {ev.executions && ev.executions.length > 0 ? ev.executions.map((x) => `tick ${x.tick}`).join(", ") : "never"}
                  </span>
                  {isOwner && (
                    <>
                      <button
                        type="button"
                        className="btn-ghost ml-auto"
                        onClick={() =>
                          void api
                            .updateEvent(timeline.id, ev.id, { ...ev, enabled: !ev.enabled })
                            .then(async () => setEvents((await api.listEvents(timeline.id)).events))
                            .catch(() => undefined)
                        }
                      >
                        {ev.enabled ? "Disable" : "Enable"}
                      </button>
                      <button
                        type="button"
                        className="btn-ghost"
                        onClick={() =>
                          void api
                            .deleteEvent(timeline.id, ev.id)
                            .then(async () => setEvents((await api.listEvents(timeline.id)).events))
                            .catch(() => undefined)
                        }
                      >
                        Delete
                      </button>
                    </>
                  )}
                </div>
                <p className="mt-1 text-xs text-slate-500">
                  Effects: {ev.effects.map((ef) => `${nameOf(ef.faction_id)}.${ef.field} ${ef.delta >= 0 ? "+" : ""}${ef.delta}`).join("; ")}
                </p>
              </li>
            ))}
          </ul>
        )}

        {isOwner && (
          <form className="mt-4 space-y-3 border-t border-slate-200 pt-4 dark:border-slate-700" onSubmit={createEvent}>
            <h4 className="font-semibold text-slate-800 dark:text-slate-100">New event</h4>
            <div className="flex flex-wrap items-end gap-2">
              <div>
                <label className="label" htmlFor="ev-name">Name</label>
                <input id="ev-name" className="field" required value={evName} onChange={(e) => setEvName(e.target.value)} placeholder="Harvest festival" />
              </div>
              <div>
                <label className="label" htmlFor="ev-kind">Kind</label>
                <select id="ev-kind" className="field" value={evKind} onChange={(e) => setEvKind(e.target.value as "scheduled" | "conditional")}>
                  <option value="scheduled">Scheduled</option>
                  <option value="conditional">Conditional (one-time)</option>
                </select>
              </div>
              {evKind === "scheduled" ? (
                <div>
                  <label className="label" htmlFor="ev-tick">Tick</label>
                  <input id="ev-tick" type="number" min={1} className="field w-28" value={evTick} onChange={(e) => setEvTick(num(e.target.value))} />
                </div>
              ) : (
                <PredicateBuilder factions={factions} value={evPredicate} onChange={setEvPredicate} />
              )}
              <div>
                <label className="label" htmlFor="ev-pri">Priority</label>
                <input id="ev-pri" type="number" className="field w-24" value={evPriority} onChange={(e) => setEvPriority(num(e.target.value))} />
              </div>
            </div>
            <div className="space-y-2">
              <span className="label">Effects</span>
              {evEffects.map((ef, i) => (
                <div key={i} className="flex flex-wrap items-end gap-2">
                  <select aria-label={`Effect ${i + 1} field`} className="field w-auto" value={ef.field} onChange={(e) => setEvEffects((prev) => prev.map((x, idx) => (idx === i ? { ...x, field: e.target.value } : x)))}>
                    {EFFECT_FIELDS.map((f) => <option key={f} value={f}>{f}</option>)}
                  </select>
                  <select aria-label={`Effect ${i + 1} faction`} className="field w-auto" value={ef.faction_id} onChange={(e) => setEvEffects((prev) => prev.map((x, idx) => (idx === i ? { ...x, faction_id: e.target.value } : x)))}>
                    <option value="">Faction…</option>
                    {factions.map((f) => <option key={f.id} value={f.id}>{f.name}</option>)}
                  </select>
                  {ef.field === "relationship" && (
                    <select aria-label={`Effect ${i + 1} target faction`} className="field w-auto" value={ef.target_faction_id} onChange={(e) => setEvEffects((prev) => prev.map((x, idx) => (idx === i ? { ...x, target_faction_id: e.target.value } : x)))}>
                      <option value="">Target…</option>
                      {factions.map((f) => <option key={f.id} value={f.id}>{f.name}</option>)}
                    </select>
                  )}
                  <input aria-label={`Effect ${i + 1} delta`} type="number" className="field w-28" value={ef.delta} onChange={(e) => setEvEffects((prev) => prev.map((x, idx) => (idx === i ? { ...x, delta: num(e.target.value) } : x)))} />
                  <button type="button" className="btn-ghost" onClick={() => setEvEffects((prev) => prev.filter((_, idx) => idx !== i))}>Remove</button>
                </div>
              ))}
              <button type="button" className="btn-ghost" onClick={() => setEvEffects((prev) => [...prev, { field: "food", faction_id: "", target_faction_id: "", delta: 0 }])}>
                + Add effect
              </button>
            </div>
            <button type="submit" className="btn-primary">Create event</button>
          </form>
        )}
      </div>
    </div>
  );
}

// ---------- Inspector ----------

function InspectorTab({ timeline, factions, isOwner, onError }: { timeline: Timeline; factions: Faction[]; isOwner: boolean; onError: (m: string | null) => void }) {
  const [ticks, setTicks] = useState<number[]>([]);
  const [tick, setTick] = useState<number>(timeline.current_tick);
  const [snap, setSnap] = useState<Snapshot | null>(null);
  const [replay, setReplay] = useState<{ match: boolean; computed_hash: string; stored_hash: string } | null>(null);
  const [loading, setLoading] = useState(false);

  useEffect(() => {
    let cancelled = false;
    api
      .listSnapshots(timeline.id)
      .then(async (r) => {
        if (cancelled) return;
        setTicks(r.snapshots.map((s) => s.tick));
        const t = timeline.current_tick;
        setTick(t);
        const s = await api.getSnapshot(timeline.id, t);
        if (!cancelled) setSnap(s);
      })
      .catch((e: unknown) => {
        if (!cancelled) onError(e instanceof Error ? e.message : "Failed to load snapshots");
      });
    return () => {
      cancelled = true;
    };
  }, [timeline.id]); // eslint-disable-line react-hooks/exhaustive-deps

  async function loadTick(t: number) {
    setTick(t);
    setReplay(null);
    setLoading(true);
    try {
      setSnap(await api.getSnapshot(timeline.id, t));
    } catch (e) {
      onError(e instanceof Error ? e.message : "Failed to load snapshot");
    } finally {
      setLoading(false);
    }
  }

  const nameOf = (id: string) => factions.find((f) => f.id === id)?.name ?? id.slice(0, 8);
  const state: SimState | null = snap?.state ?? null;

  return (
    <div className="card">
      <h3 className="mb-2 font-semibold text-slate-900 dark:text-slate-100">Historical state inspector — {timeline.name}</h3>
      <div className="mb-3 flex flex-wrap items-end gap-2">
        <div>
          <label className="label" htmlFor="insp-tick">Tick</label>
          <select id="insp-tick" className="field" value={tick} onChange={(e) => void loadTick(num(e.target.value))}>
            {(ticks.length ? ticks : [timeline.current_tick]).map((t) => (
              <option key={t} value={t}>Tick {t}</option>
            ))}
          </select>
        </div>
        <input
          aria-label="Tick slider"
          type="range"
          min={ticks[0] ?? 0}
          max={ticks[ticks.length - 1] ?? timeline.current_tick}
          value={tick}
          onChange={(e) => void loadTick(num(e.target.value))}
          className="w-48"
        />
        {isOwner && ticks.length > 0 && (
          <button
            type="button"
            className="btn-primary"
            onClick={() =>
              void api
                .replay(timeline.id, tick)
                .then((r) => setReplay(r))
                .catch((e: unknown) => onError(e instanceof Error ? e.message : "Replay failed"))
            }
          >
            Replay to this tick &amp; verify
          </button>
        )}
      </div>
      {loading && <p className="text-sm text-slate-500">Loading snapshot…</p>}
      {replay && (
        <p className="mb-3 rounded-md bg-slate-100 px-3 py-2 text-sm dark:bg-slate-800 dark:text-slate-200" role="status">
          Replay {replay.match ? "matches" : "MISMATCH"} — computed <code>{replay.computed_hash.slice(0, 16)}…</code> vs stored <code>{replay.stored_hash.slice(0, 16)}…</code>
        </p>
      )}
      {snap && <p className="mb-2 break-all text-xs text-slate-400">State hash (SHA-256): {snap.state_hash}</p>}
      {state ? (
        <div className="overflow-x-auto">
          <table className="w-full min-w-[640px]">
            <thead>
              <tr>
                <th className="th">Faction</th>
                {METRICS.map((m) => (
                  <th key={m} className="th">{m}</th>
                ))}
              </tr>
            </thead>
            <tbody>
              {state.factions.map((f) => (
                <tr key={f.id} className="border-t border-slate-100 dark:border-slate-800">
                  <td className="td font-medium dark:text-slate-100">{nameOf(f.id)}</td>
                  {METRICS.map((m) => (
                    <td key={m} className="td dark:text-slate-200">{f[m]}</td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
          {state.relationships.length > 0 && (
            <p className="mt-3 text-sm text-slate-500">
              Relationships: {state.relationships.map((r) => `${nameOf(r.source_faction_id)} → ${nameOf(r.target_faction_id)}: ${r.score} (${r.status})`).join(" · ")}
            </p>
          )}
        </div>
      ) : (
        <p className="text-sm text-slate-500">No snapshot loaded.</p>
      )}
    </div>
  );
}

// ---------- Compare ----------

function CompareTab({ timelines, factions, onError }: { timelines: Timeline[]; factions: Faction[]; onError: (m: string | null) => void }) {
  const [aId, setAId] = useState("");
  const [bId, setBId] = useState("");
  const [result, setResult] = useState<CompareResult | null>(null);
  const [series, setSeries] = useState<{ tick: number; a: number; b: number }[]>([]);
  const [metric, setMetric] = useState<Metric>("population");
  const [chartFaction, setChartFaction] = useState("");

  useEffect(() => {
    if (!aId && timelines[0]) setAId(timelines[0].id);
    if (!bId && timelines[1]) setBId(timelines[1].id);
    if (!chartFaction && factions[0]) setChartFaction(factions[0].id);
  }, [timelines, factions, aId, bId, chartFaction]);

  async function runCompare() {
    onError(null);
    if (!aId || !bId || aId === bId) {
      onError("Select two different timelines to compare.");
      return;
    }
    try {
      const [cmp, sa, sb] = await Promise.all([api.compare(aId, bId), api.listSnapshotsFull(aId), api.listSnapshotsFull(bId)]);
      setResult(cmp);
      const fid = chartFaction || factions[0]?.id || "";
      const byTickA = new Map(sa.snapshots.map((s) => [s.tick, s.state.factions.find((f) => f.id === fid)?.[metric] ?? 0]));
      const byTickB = new Map(sb.snapshots.map((s) => [s.tick, s.state.factions.find((f) => f.id === fid)?.[metric] ?? 0]));
      const allTicks = [...new Set([...byTickA.keys(), ...byTickB.keys()])].sort((x, y) => x - y);
      setSeries(allTicks.map((t) => ({ tick: t, a: byTickA.get(t) ?? 0, b: byTickB.get(t) ?? 0 })));
    } catch (e) {
      onError(e instanceof Error ? e.message : "Comparison failed");
    }
  }

  const nameOf = (id: string) => factions.find((f) => f.id === id)?.name ?? id.slice(0, 8);
  const tlName = (id: string) => timelines.find((t) => t.id === id)?.name ?? id.slice(0, 8);

  return (
    <div className="space-y-4">
      <div className="card">
        <h3 className="mb-3 font-semibold text-slate-900 dark:text-slate-100">Compare timelines</h3>
        <div className="flex flex-wrap items-end gap-2">
          <div>
            <label className="label" htmlFor="cmp-a">Timeline A</label>
            <select id="cmp-a" className="field" value={aId} onChange={(e) => setAId(e.target.value)}>
              <option value="">Select…</option>
              {timelines.map((t) => <option key={t.id} value={t.id}>{t.name} (tick {t.current_tick})</option>)}
            </select>
          </div>
          <div>
            <label className="label" htmlFor="cmp-b">Timeline B</label>
            <select id="cmp-b" className="field" value={bId} onChange={(e) => setBId(e.target.value)}>
              <option value="">Select…</option>
              {timelines.map((t) => <option key={t.id} value={t.id}>{t.name} (tick {t.current_tick})</option>)}
            </select>
          </div>
          <div>
            <label className="label" htmlFor="cmp-metric">Chart metric</label>
            <select id="cmp-metric" className="field" value={metric} onChange={(e) => setMetric(e.target.value as Metric)}>
              {METRICS.map((m) => <option key={m} value={m}>{m}</option>)}
            </select>
          </div>
          <div>
            <label className="label" htmlFor="cmp-faction">Chart faction</label>
            <select id="cmp-faction" className="field" value={chartFaction} onChange={(e) => setChartFaction(e.target.value)}>
              {factions.map((f) => <option key={f.id} value={f.id}>{f.name}</option>)}
            </select>
          </div>
          <button type="button" className="btn-primary" onClick={() => void runCompare()}>Compare</button>
        </div>
        {result && (
          <p className="mt-3 text-sm text-slate-600 dark:text-slate-300">
            A: <strong>{result.a.name}</strong> @ tick {result.a.tick} · B: <strong>{result.b.name}</strong> @ tick {result.b.tick} · events executed A={result.events_executed.a} B={result.events_executed.b}
            {result.divergence_tick !== null && <> · <strong>first divergence at tick {result.divergence_tick}</strong></>}
            {result.divergence_tick === null && <> · no divergence in shared ticks</>}
          </p>
        )}
      </div>

      {series.length > 0 && (
        <div className="card">
          <h4 className="mb-2 font-semibold text-slate-800 dark:text-slate-100">
            {metric} over time — {nameOf(chartFaction)}
          </h4>
          <div style={{ height: 280 }}>
            <ResponsiveContainer width="100%" height="100%">
              <LineChart data={series}>
                <CartesianGrid strokeDasharray="3 3" />
                <XAxis dataKey="tick" label={{ value: "tick", position: "insideBottom", offset: -4 }} />
                <YAxis />
                <Tooltip />
                <Legend />
                <Line type="monotone" dataKey="a" name={tlName(aId)} stroke="#2563eb" dot={false} />
                <Line type="monotone" dataKey="b" name={tlName(bId)} stroke="#dc2626" dot={false} />
              </LineChart>
            </ResponsiveContainer>
          </div>
        </div>
      )}

      {result && (
        <div className="card overflow-x-auto">
          <h4 className="mb-2 font-semibold text-slate-800 dark:text-slate-100">Side-by-side state (diff = A − B)</h4>
          <table className="w-full min-w-[760px]">
            <thead>
              <tr>
                <th className="th">Faction</th>
                {METRICS.map((m) => (
                  <th key={m} className="th">{m} (A / B / diff)</th>
                ))}
              </tr>
            </thead>
            <tbody>
              {result.factions.map((fd) => (
                <tr key={fd.faction_id} className="border-t border-slate-100 dark:border-slate-800">
                  <td className="td font-medium dark:text-slate-100">{fd.name || nameOf(fd.faction_id)}</td>
                  {METRICS.map((m) => {
                    const f = fd.fields[m];
                    return (
                      <td key={m} className="td whitespace-nowrap dark:text-slate-200">
                        {f ? `${f.a} / ${f.b} / ${f.diff >= 0 ? "+" : ""}${f.diff} (${formatPct(f.pct)})` : "—"}
                      </td>
                    );
                  })}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
}

// ---------- Data tab ----------

function DataTab({
  universe,
  isOwner,
  onError,
  onImported,
}: {
  universe: Universe;
  isOwner: boolean;
  onError: (m: string | null) => void;
  onImported: () => void;
}) {
  const [shares, setShares] = useState<User[]>([]);
  const [shareEmail, setShareEmail] = useState("");
  const fileRef = useRef<HTMLInputElement>(null);

  useEffect(() => {
    if (!isOwner) return;
    api.listShares(universe.id).then((r) => setShares(r.shares)).catch(() => undefined);
  }, [universe.id, isOwner]);

  async function exportJson() {
    onError(null);
    try {
      const doc = await api.exportUniverse(universe.id);
      const blob = new Blob([JSON.stringify(doc, null, 2)], { type: "application/json" });
      const url = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = url;
      a.download = `chronos-${universe.id}.json`;
      a.click();
      URL.revokeObjectURL(url);
    } catch (e) {
      onError(e instanceof Error ? e.message : "Export failed");
    }
  }

  async function importFile(file: File) {
    onError(null);
    try {
      const doc: unknown = JSON.parse(await file.text());
      await api.importUniverse(doc);
      onImported();
    } catch (e) {
      onError(e instanceof Error ? e.message : "Import failed");
    }
  }

  return (
    <div className="grid gap-4 lg:grid-cols-2">
      <div className="card">
        <h3 className="mb-2 font-semibold text-slate-900 dark:text-slate-100">Import / export</h3>
        <p className="mb-3 text-sm text-slate-500">Versioned JSON (schema v1) containing the universe, factions, relationships, timelines, rules, events, execution history and snapshots. Credentials are never exported.</p>
        <div className="flex flex-wrap gap-2">
          <button type="button" className="btn-primary" onClick={() => void exportJson()}>Export JSON</button>
          {isOwner && (
            <>
              <input ref={fileRef} type="file" accept="application/json" className="hidden" aria-label="Import file" onChange={(e) => { const f = e.target.files?.[0]; if (f) void importFile(f); e.target.value = ""; }} />
              <button type="button" className="btn-ghost" onClick={() => fileRef.current?.click()}>Import JSON</button>
            </>
          )}
        </div>
      </div>
      <div className="card">
        <h3 className="mb-2 font-semibold text-slate-900 dark:text-slate-100">Read-only sharing</h3>
        {isOwner ? (
          <>
            {shares.length === 0 ? (
              <p className="text-sm text-slate-500">Not shared with anyone.</p>
            ) : (
              <ul className="mb-3 space-y-1 text-sm dark:text-slate-200">
                {shares.map((u) => (
                  <li key={u.id} className="flex items-center gap-2">
                    <span>{u.email}</span>
                    <button type="button" className="btn-ghost" onClick={() => void api.removeShare(universe.id, u.id).then(async () => setShares((await api.listShares(universe.id)).shares)).catch(() => undefined)}>
                      Revoke
                    </button>
                  </li>
                ))}
              </ul>
            )}
            <form
              className="flex items-end gap-2"
              onSubmit={(e) => {
                e.preventDefault();
                void api
                  .addShare(universe.id, shareEmail.trim())
                  .then(async () => {
                    setShareEmail("");
                    setShares((await api.listShares(universe.id)).shares);
                  })
                  .catch((err: unknown) => onError(err instanceof Error ? err.message : "Share failed"));
              }}
            >
              <div>
                <label className="label" htmlFor="share-email">Share with email</label>
                <input id="share-email" type="email" required className="field" value={shareEmail} onChange={(e) => setShareEmail(e.target.value)} placeholder="colleague@example.com" />
              </div>
              <button type="submit" className="btn-primary">Share read-only</button>
            </form>
          </>
        ) : (
          <p className="text-sm text-slate-500">This universe is shared with you read-only by its owner.</p>
        )}
      </div>
    </div>
  );
}

// ---------- Settings ----------

function SettingsPage({ user, onUpdated }: { user: User; onUpdated: (u: User) => void }) {
  const [name, setName] = useState(user.display_name);
  const [password, setPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [done, setDone] = useState(false);

  return (
    <div className="card max-w-xl">
      <h2 className="mb-1 text-xl font-bold text-slate-900 dark:text-white">User settings</h2>
      <p className="mb-4 text-sm text-slate-500">{user.email}</p>
      <ErrorBanner message={error} />
      {done && <p className="mb-3 rounded-md bg-green-50 px-3 py-2 text-sm text-green-800 dark:bg-green-950 dark:text-green-200">Profile updated.</p>}
      <form
        className="space-y-3"
        onSubmit={(e) => {
          e.preventDefault();
          setError(null);
          setDone(false);
          void api
            .updateMe(name.trim(), password || undefined)
            .then((u) => {
              onUpdated(u);
              setPassword("");
              setDone(true);
            })
            .catch((err: unknown) => setError(err instanceof Error ? err.message : "Update failed"));
        }}
      >
        <div>
          <label className="label" htmlFor="set-name">Display name</label>
          <input id="set-name" className="field" value={name} onChange={(e) => setName(e.target.value)} />
        </div>
        <div>
          <label className="label" htmlFor="set-pass">New password (leave blank to keep)</label>
          <input id="set-pass" type="password" minLength={8} className="field" value={password} onChange={(e) => setPassword(e.target.value)} autoComplete="new-password" />
        </div>
        <button type="submit" className="btn-primary">Save settings</button>
      </form>
    </div>
  );
}

// ---------- App root ----------

type View = { kind: "dashboard" } | { kind: "universe"; id: string } | { kind: "settings" };

export default function App() {
  const [user, setUser] = useState<User | null>(null);
  const [checking, setChecking] = useState(true);
  const [view, setView] = useState<View>({ kind: "dashboard" });
  const [dark, setDark] = useState(() => localStorage.getItem("chronos-theme") === "dark");
  const [dashRefresh, setDashRefresh] = useState(0);

  useEffect(() => {
    document.documentElement.classList.toggle("dark", dark);
    localStorage.setItem("chronos-theme", dark ? "dark" : "light");
  }, [dark]);

  useEffect(() => {
    api
      .me()
      .then(setUser)
      .catch(() => setUser(null))
      .finally(() => setChecking(false));
  }, []);

  if (checking) {
    return (
      <div className="flex min-h-screen items-center justify-center bg-slate-100 dark:bg-slate-950">
        <p className="text-slate-500">Loading Chronos…</p>
      </div>
    );
  }

  if (!user) {
    return (
      <div className={dark ? "dark" : ""}>
        <AuthPage onAuthed={setUser} />
      </div>
    );
  }

  return (
    <div className="min-h-screen bg-slate-100 dark:bg-slate-950">
      <header className="border-b border-slate-200 bg-white dark:border-slate-700 dark:bg-slate-900">
        <div className="mx-auto flex max-w-7xl flex-wrap items-center justify-between gap-2 px-4 py-3">
          <div className="flex items-center gap-3">
            <span className="text-lg font-bold text-slate-900 dark:text-white">Chronos</span>
            <nav className="flex gap-1" aria-label="Main">
              <button type="button" className={view.kind === "dashboard" ? "btn-primary" : "btn-ghost"} onClick={() => { setView({ kind: "dashboard" }); setDashRefresh((n) => n + 1); }}>
                Universes
              </button>
              <button type="button" className={view.kind === "settings" ? "btn-primary" : "btn-ghost"} onClick={() => setView({ kind: "settings" })}>
                Settings
              </button>
            </nav>
          </div>
          <div className="flex items-center gap-2">
            <span className="hidden text-sm text-slate-500 sm:inline">{user.email}</span>
            <button type="button" className="btn-ghost" onClick={() => setDark((d) => !d)} aria-label="Toggle theme">
              {dark ? "Light theme" : "Dark theme"}
            </button>
            <button
              type="button"
              className="btn-ghost"
              onClick={() =>
                void api.logout().then(() => {
                  setUser(null);
                  setView({ kind: "dashboard" });
                })
              }
            >
              Log out
            </button>
          </div>
        </div>
      </header>
      <main className="mx-auto max-w-7xl px-4 py-6">
        {view.kind === "dashboard" && <Dashboard refreshKey={dashRefresh} onOpen={(id) => setView({ kind: "universe", id })} />}
        {view.kind === "universe" && (
          <UniverseView
            key={view.id}
            universeId={view.id}
            onBack={() => {
              setView({ kind: "dashboard" });
              setDashRefresh((n) => n + 1);
            }}
          />
        )}
        {view.kind === "settings" && <SettingsPage user={user} onUpdated={setUser} />}
      </main>
    </div>
  );
}
