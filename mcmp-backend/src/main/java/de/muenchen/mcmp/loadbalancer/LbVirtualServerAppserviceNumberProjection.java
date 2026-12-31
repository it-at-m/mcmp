package de.muenchen.mcmp.loadbalancer;

public interface LbVirtualServerAppserviceNumberProjection {
    Long getVirtualServerId();
    String getAppserviceNumber();
}
