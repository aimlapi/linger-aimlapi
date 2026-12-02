import { normalizeLocalPiModel } from "@linger/service-kit/local-pi-model";
import type { components } from "@linger/wire-contracts/teamhub-public/types";

type Schemas = components["schemas"];

/** Inference engine names read the same in every language. */
const engineBadgeLabels: Record<Schemas["LocalModelEngine"], string> = {
  "llama.cpp": "llama.cpp",
  polystrata: "PolyStrata",
  strata: "Strata",
};

/** Whether an inference engine is an accelerated engine that always merits a badge. */
export function isAcceleratedEngine(
  engine: Schemas["LocalModelEngine"] | undefined,
): boolean {
  return engine === "polystrata" || engine === "strata";
}

/** Compact engine pill label from the structured `engine` field. */
export function engineBadgeCopy(
  engine: Schemas["LocalModelEngine"] | undefined,
): string | undefined {
  if (!engine) return undefined;
  return Object.hasOwn(engineBadgeLabels, engine)
    ? engineBadgeLabels[engine]
    : undefined;
}

/** Engine badge label shown when multiple engines exist or the engine is accelerated. */
export function resolveEngineBadge(
  engine: Schemas["LocalModelEngine"] | undefined,
  showEngineBadge: boolean,
): string | undefined {
  return showEngineBadge || isAcceleratedEngine(engine)
    ? engineBadgeCopy(engine)
    : undefined;
}

export interface LocalModelEngineBadge {
  readonly engine: Schemas["LocalModelEngine"];
  readonly label: string;
  readonly title: string;
}

/**
 * Engine badges keyed by normalized Pi model ID when a Computer exposes
 * multiple local inference engines or an accelerated engine such as PolyStrata.
 */
export function localModelEngineBadges(
  localModels: Schemas["LocalModelsView"] | undefined,
): ReadonlyMap<string, LocalModelEngineBadge> {
  const badges = new Map<string, LocalModelEngineBadge>();
  if (!localModels?.available) return badges;
  const engines = new Set(
    localModels.models.map((entry) => entry.model.engine).filter(Boolean),
  );
  const multiEngine = engines.size > 1;
  for (const entry of localModels.models) {
    const { engine, engine_label, pi_model } = entry.model;
    if (!pi_model || !engine) continue;
    const label = resolveEngineBadge(engine, multiEngine);
    if (!label) continue;
    badges.set(normalizeLocalPiModel(pi_model), {
      engine,
      label,
      title: engine_label ?? label,
    });
  }
  return badges;
}
