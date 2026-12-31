import type { AppserviceGreenItStatistics } from "@/types/AppserviceGreenItStatistics";

import { describe, expect, test } from "vitest";

import { getGreenItRanking } from "@/util/greenItStatistics";

const gross: AppserviceGreenItStatistics = {
  name: "Groß",
  favorite: false,
  onlyPoweredOff: false,
  totalCpu: 100,
  savedCpu: 20,
  totalRamMb: 102400,
  savedRamMb: 51200,
};
const klein: AppserviceGreenItStatistics = {
  name: "Klein",
  favorite: false,
  onlyPoweredOff: false,
  totalCpu: 10,
  savedCpu: 5,
  totalRamMb: 10240,
  savedRamMb: 1024,
};
const ohnePotenzial: AppserviceGreenItStatistics = {
  name: "Null",
  favorite: false,
  onlyPoweredOff: true,
  totalCpu: 0,
  savedCpu: 0,
  totalRamMb: 0,
  savedRamMb: 0,
};
const statistics: AppserviceGreenItStatistics[] = [gross, klein, ohnePotenzial];

describe("Green-IT Ranking", () => {
  test("sortiert Prozentwerte nach dem Anteil am jeweiligen Service", () => {
    expect(getGreenItRanking(statistics, "cpu", "percentage")).toEqual([
      { name: "Klein", value: 50, favorite: false, rank: 1 },
      { name: "Groß", value: 20, favorite: false, rank: 2 },
    ]);
  });

  test("sortiert absolute CPU-Einsparung nach Cores", () => {
    expect(getGreenItRanking(statistics, "cpu", "absolute")).toEqual([
      { name: "Groß", value: 20, favorite: false, rank: 1 },
      { name: "Klein", value: 5, favorite: false, rank: 2 },
    ]);
  });

  test("rechnet RAM für absolute Werte in GB um", () => {
    expect(getGreenItRanking(statistics, "ram", "absolute")).toEqual([
      { name: "Groß", value: 50, favorite: false, rank: 1 },
      { name: "Klein", value: 1, favorite: false, rank: 2 },
    ]);
    expect(getGreenItRanking(statistics, "ram", "percentage", 1)).toEqual([
      { name: "Groß", value: 50, favorite: false, rank: 1 },
    ]);
  });

  test("vermeidet Division durch null und zeigt kein Potenzial ohne Ressourcen", () => {
    expect(
      getGreenItRanking(
        [
          {
            name: "Null",
            favorite: false,
            onlyPoweredOff: false,
            totalCpu: 0,
            savedCpu: 20,
            totalRamMb: 0,
            savedRamMb: 0,
          },
        ],
        "cpu",
        "percentage"
      )
    ).toEqual([]);
  });

  test("begrenzt die Anzahl und kann Services einschließlich Nullwerten anzeigen", () => {
    const many = Array.from({ length: 60 }, (_, index) => ({
      ...gross,
      name: `Service ${index}`,
    }));
    expect(getGreenItRanking(many, "cpu", "absolute")).toHaveLength(10);
    expect(getGreenItRanking(many, "cpu", "absolute", 20)).toHaveLength(20);
    expect(getGreenItRanking(many, "cpu", "absolute", 50)).toHaveLength(50);
    expect(
      getGreenItRanking(statistics, "cpu", "absolute", 10, true)
    ).toContainEqual({
      name: "Null",
      value: 0,
      favorite: false,
      rank: 3,
    });
  });

  test("zeigt Favoriten zusätzlich zu den Top-Plätzen ohne Duplikate und mit echtem Rang", () => {
    const services = [
      { ...gross, favorite: true },
      { ...klein },
      {
        ...ohnePotenzial,
        name: "Favorit ohne Potenzial",
        favorite: true,
        totalCpu: 4,
      },
    ];
    expect(getGreenItRanking(services, "cpu", "absolute", 2)).toEqual([
      { name: "Groß", value: 20, favorite: true, rank: 1 },
      { name: "Favorit ohne Potenzial", value: 0, favorite: true, rank: 3 },
      { name: "Klein", value: 5, favorite: false, rank: 2 },
    ]);
  });

  test("zeigt den echten Rang eines Favoriten außerhalb der Topliste", () => {
    const services = Array.from({ length: 12 }, (_, index) => ({
      ...gross,
      name: `Service ${index}`,
      savedCpu: 12 - index,
      favorite: index === 11,
    }));
    const ranking = getGreenItRanking(services, "cpu", "absolute", 10);
    expect(ranking).toHaveLength(11);
    expect(ranking[0]).toEqual({
      name: "Service 11",
      value: 1,
      favorite: true,
      rank: 12,
    });
    expect(ranking[1]?.rank).toBe(1);
  });

  test("zeigt bei fehlenden Gesamtressourcen für Favoriten keinen Prozentwert", () => {
    const favorite = { ...ohnePotenzial, favorite: true };
    expect(getGreenItRanking([favorite], "cpu", "percentage")).toEqual([
      { name: "Null", value: null, favorite: true, rank: null },
    ]);
  });
});
