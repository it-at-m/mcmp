package de.muenchen.mcmp.appservice;

/** Aggregierte Ressourcenwerte ohne Informationen zu einzelnen Servern. */
public interface AppserviceGreenItStatistics {
    String getName();
    Boolean getFavorite();
    Boolean getOnlyPoweredOff();
    Long getTotalCpu();
    Long getTotalRamMb();
    Long getSavedCpu();
    Long getSavedRamMb();
}
