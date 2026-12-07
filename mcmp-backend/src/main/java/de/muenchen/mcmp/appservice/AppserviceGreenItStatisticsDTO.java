package de.muenchen.mcmp.appservice;

/** Öffentlich sichtbare Vergleichswerte ohne Server- oder Service-IDs. */
public record AppserviceGreenItStatisticsDTO(
        String name,
        Boolean favorite,
        Boolean onlyPoweredOff,
        Long totalCpu,
        Long totalRamMb,
        Long savedCpu,
        Long savedRamMb
) {
    public static AppserviceGreenItStatisticsDTO from(AppserviceGreenItStatistics statistics) {
        return new AppserviceGreenItStatisticsDTO(statistics.getName(), statistics.getFavorite(), statistics.getOnlyPoweredOff(), statistics.getTotalCpu(),
                statistics.getTotalRamMb(), statistics.getSavedCpu(), statistics.getSavedRamMb());
    }
}
