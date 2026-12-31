package de.muenchen.mcmp.appservice;

import com.fasterxml.jackson.annotation.JsonInclude;

/** Aggregierte Vergleichswerte; Service-IDs nur bei Detailzugriff. */
public record AppserviceGreenItStatisticsDTO(
        @JsonInclude(JsonInclude.Include.NON_NULL) Long id,
        String name,
        Boolean favorite,
        Boolean onlyPoweredOff,
        Long totalCpu,
        Long totalRamMb,
        Long savedCpu,
        Long savedRamMb
) {
    public static AppserviceGreenItStatisticsDTO from(AppserviceGreenItStatistics statistics) {
        return new AppserviceGreenItStatisticsDTO(statistics.getId(), statistics.getName(), statistics.getFavorite(), statistics.getOnlyPoweredOff(), statistics.getTotalCpu(),
                statistics.getTotalRamMb(), statistics.getSavedCpu(), statistics.getSavedRamMb());
    }
}
