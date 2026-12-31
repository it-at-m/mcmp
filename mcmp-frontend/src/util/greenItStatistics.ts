import type { AppserviceGreenItStatistics } from "@/types/AppserviceGreenItStatistics";

export type GreenItResource = "cpu" | "ram";
export type GreenItRanking = "percentage" | "absolute";

export function getGreenItRanking(
  statistics: AppserviceGreenItStatistics[],
  resource: GreenItResource,
  ranking: GreenItRanking,
  limit = 10,
  includeZero = false
) {
  const ranked = statistics
    .map((item) => {
      const total = resource === "cpu" ? item.totalCpu : item.totalRamMb;
      const saved = resource === "cpu" ? item.savedCpu : item.savedRamMb;
      const value =
        ranking === "percentage"
          ? total > 0
            ? (saved / total) * 100
            : null
          : resource === "ram"
            ? saved / 1024
            : saved;
      return {
        ...(item.id != null ? { id: item.id } : {}),
        name: item.name,
        value,
        favorite: item.favorite,
      };
    })
    .sort((a, b) => {
      if (a.value === null)
        return b.value === null ? a.name.localeCompare(b.name, "de") : 1;
      if (b.value === null) return -1;
      return b.value - a.value || a.name.localeCompare(b.name, "de");
    })
    .map((item, index) => ({
      ...item,
      rank: item.value === null ? null : index + 1,
    }));
  const favorites = ranked.filter((item) => item.favorite);
  const top = ranked
    .filter((item) => item.value !== null && (includeZero || item.value > 0))
    .slice(0, limit)
    .filter((item) => !item.favorite);
  return [...favorites, ...top];
}
