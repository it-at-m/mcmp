package de.muenchen.mcmp.snowConfig;

public interface SnowConfigWithDecryptedPassword {

    String getApiDescripton();

    String getApiEndpoint();

    Boolean getEnabled();

    String getProxy();

    Boolean getUseProxy();

    String getApiClientAuthUrl();

    String getApiClientId();

    String getApiClientSecret();

    Integer getMaxJobsPerMinute();
}
