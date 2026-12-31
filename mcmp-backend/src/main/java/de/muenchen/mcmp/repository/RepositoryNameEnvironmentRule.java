package de.muenchen.mcmp.repository;

import de.muenchen.mcmp.types.EnvironmentType;

public final class RepositoryNameEnvironmentRule {

    private RepositoryNameEnvironmentRule() {}

    public static boolean isAllowed(final String name, final EnvironmentType environment) {
        return (name.endsWith("-test")
                        && (environment == EnvironmentType.C || environment == EnvironmentType.K))
                || (name.endsWith("-prod") && environment == EnvironmentType.P);
    }

    public static String errorMessage(final String name) {
        if (name.endsWith("-test")) {
            return "Repository-Namen mit '-test' sind nur für Anwendungsservices der Umgebung C oder K erlaubt.";
        }
        return "Repository-Namen mit '-prod' sind nur für Anwendungsservices der Umgebung P erlaubt.";
    }
}
