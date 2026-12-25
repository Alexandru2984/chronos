import { RotateCcw } from 'lucide-react';
import { DEFAULT_RULE_CONFIG, type RuleConfig } from '../types/chronos';

interface RuleConfigEditorProps {
  value: RuleConfig;
  onChange: (cfg: RuleConfig) => void;
  disabled?: boolean;
}

const FIELDS: Array<{
  key: keyof RuleConfig;
  label: string;
  hint: string;
  min: number;
  max: number;
}> = [
  { key: 'food_production_per_pop', label: 'Food Production / Pop', hint: 'Default: 2', min: 0, max: 10000 },
  { key: 'food_consumption_per_pop', label: 'Food Consumption / Pop', hint: 'Default: 1', min: 0, max: 10000 },
  { key: 'energy_production_per_pop', label: 'Energy Production / Pop', hint: 'Default: 1', min: 0, max: 10000 },
  { key: 'energy_consumption_per_pop', label: 'Energy Consumption / Pop', hint: 'Default: 1', min: 0, max: 10000 },
  { key: 'materials_production_num', label: 'Materials Numerator', hint: 'floor(pop * num / den), default: 1', min: 0, max: 10000 },
  { key: 'materials_production_den', label: 'Materials Denominator', hint: 'Must be >= 1, default: 10', min: 1, max: 10000 },
  { key: 'population_growth_bps', label: 'Population Growth (bps)', hint: '100 bps = 1.00% per tick', min: 0, max: 50000 },
  { key: 'shortage_population_decline_bps', label: 'Shortage Decline (bps)', hint: '200 bps = 2.00% decline on shortage', min: 0, max: 10000 },
  { key: 'shortage_stability_penalty', label: 'Shortage Stability Penalty', hint: 'Points lost per shortage tick (default: 20)', min: 0, max: 1000 },
  { key: 'normal_stability_recovery', label: 'Normal Stability Recovery', hint: 'Points recovered per stable tick (default: 5)', min: 0, max: 1000 },
  { key: 'tech_production_bonus_bps', label: 'Tech Production Bonus (bps / tech)', hint: 'Optional production boost per tech point (default: 0)', min: -1000, max: 1000 },
  { key: 'tech_consumption_modifier_bps', label: 'Tech Consumption Mod (bps / tech)', hint: 'Optional consumption modifier per tech point (default: 0)', min: -1000, max: 1000 },
];

export function RuleConfigEditor({ value, onChange, disabled = false }: RuleConfigEditorProps) {
  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between">
        <p className="text-sm text-slate-600 dark:text-slate-400">
          Integer-deterministic physics parameters applied every simulation tick (1 basis point = 0.01%).
        </p>
        {!disabled && (
          <button
            type="button"
            onClick={() => onChange({ ...DEFAULT_RULE_CONFIG })}
            className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium border border-slate-300 dark:border-slate-700 hover:bg-slate-100 dark:hover:bg-slate-800"
          >
            <RotateCcw className="w-3.5 h-3.5" />
            Reset Defaults
          </button>
        )}
      </div>

      <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-4">
        {FIELDS.map((f) => (
          <label key={f.key} className="block space-y-1">
            <span className="text-xs font-medium text-slate-700 dark:text-slate-300">{f.label}</span>
            <input
              type="number"
              disabled={disabled}
              min={f.min}
              max={f.max}
              value={value[f.key]}
              onChange={(e) => {
                const parsed = parseInt(e.target.value, 10);
                onChange({ ...value, [f.key]: Number.isNaN(parsed) ? 0 : parsed });
              }}
              className="w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-950 px-3 py-2 text-sm text-slate-900 dark:text-white focus:outline-none focus:ring-2 focus:ring-cosmos-500 disabled:opacity-60"
            />
            <span className="block text-[11px] text-slate-500 dark:text-slate-400">{f.hint}</span>
          </label>
        ))}
      </div>
    </div>
  );
}
