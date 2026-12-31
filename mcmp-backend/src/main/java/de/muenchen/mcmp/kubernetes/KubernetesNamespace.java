package de.muenchen.mcmp.kubernetes;

import de.muenchen.mcmp.appservice.Appservice;
import de.muenchen.mcmp.common.AbstractEntity;
import de.muenchen.mcmp.types.EnvironmentType;
import jakarta.persistence.*;
import lombok.AllArgsConstructor;
import lombok.Getter;
import lombok.NoArgsConstructor;
import lombok.Setter;
import org.hibernate.annotations.ColumnTransformer;
import org.hibernate.annotations.OnDelete;
import org.hibernate.annotations.OnDeleteAction;

import java.time.Instant;
import java.util.LinkedHashSet;
import java.util.Set;

@Getter
@Setter
@Entity
@AllArgsConstructor
@NoArgsConstructor
@Table(
        name = "kubernetes_namespace",
        uniqueConstraints = @UniqueConstraint(name = "kubernetes_namespace_cluster_k8s_uid_key", columnNames = {"cluster_id", "k8s_uid"})
)
public class KubernetesNamespace extends AbstractEntity {

    @ManyToOne(fetch = FetchType.LAZY, optional = false)
    @JoinColumn(name = "cluster_id", nullable = false)
    @OnDelete(action = OnDeleteAction.CASCADE)
    private KubernetesCluster cluster;

    @Column(name = "name", nullable = false, columnDefinition = "text")
    private String name;

    @Column(name = "sys_id", nullable = false, unique = true, columnDefinition = "text")
    private String sysId;

    @Column(name = "sys_class", columnDefinition = "text")
    private String sysClass;

    @Column(name = "last_discovered")
    private Instant lastDiscovered;

    @Column(name = "k8s_uid", columnDefinition = "text")
    private String k8sUid;

    @Column(name = "environment")
    @ColumnTransformer(write = "?::environment_type")
    private EnvironmentType environment;

    @ManyToMany
    @JoinTable(name = "kubernetes_namespace_has_appservices",
            joinColumns = @JoinColumn(name = "kubernetes_namespace_id"),
            inverseJoinColumns = @JoinColumn(name = "appservice_id"))
    private Set<Appservice> appservices = new LinkedHashSet<>();
}