package de.muenchen.mcmp.awxConfig;

import de.muenchen.mcmp.action.ActionRepository;
import de.muenchen.mcmp.action.AwxTemplateType;
import de.muenchen.mcmp.configuration.EncryptionProperties;
import jakarta.transaction.Transactional;
import lombok.AllArgsConstructor;
import org.springframework.stereotype.Service;

import java.util.List;

@Service
@AllArgsConstructor
public class AwxConfigService {

    private static final int DEFAULT_MAX_JOBS_PER_MINUTE = 20;
    private static final int DEFAULT_CAPACITY_GREEDINESS_PCT = 80;
    private static final int DEFAULT_SYNTHETIC_PER_JOB_CAPACITY = 10;

    private final AwxConfigRepository awxConfigRepository;
    private final ActionRepository actionRepository;
    private final AwxConfigMapper awxConfigMapper;
    private final EncryptionProperties encryptionProperties;

    /**
     * Retrieves all AWX configuration entries.
     *
     * @return a list of all AWX configuration entries mapped to DTOs
     */
    // get all awx config entries
    public List<AwxConfigDTO> getAwxConfigs() {
        return awxConfigMapper.toDTOs(awxConfigRepository.findAll());
    }

    /**
     * Retrieves the AWX configuration with the specified ID, including the decrypted API password.
     *
     * @param id the ID of the AWX configuration to retrieve
     * @return the AWX configuration mapped to a DTO with the API password decrypted
     * @throws IllegalArgumentException if no AWX configuration exists for the specified ID
     */
    public AwxConfigDTO getAwxDecrypted(final Long id) {
        final AwxConfigWithDecryptedPassword awxConfig = awxConfigRepository.findByIdDecrypted(id, encryptionProperties.getPassphrase());
        if (awxConfig == null) {
            throw new IllegalArgumentException("AWX configuration with ID " + id + " does not exist.");
        }
        return AwxConfigDTO.builder()
                .id(awxConfig.getId())
                .apiDescription(awxConfig.getApiDescription())
                .apiUsername(awxConfig.getApiUsername())
                .apiPassword(awxConfig.getApiPassword())
                .apiEndpoint(awxConfig.getApiEndpoint())
                .enabled(awxConfig.getEnabled())
                .maxJobsPerMinute(awxConfig.getMaxJobsPerMinute())
                .capacityGreedinessPct(awxConfig.getCapacityGreedinessPct())
                .syntheticPerJobCapacity(awxConfig.getSyntheticPerJobCapacity())
                .mcmpAwxOrganizationId(awxConfig.getMcmpAwxOrganizationId())
                .selfTestTemplateId(awxConfig.getSelfTestTemplateId())
                .selfTestTemplateType(awxConfig.getSelfTestTemplateType() == null
                        ? null
                        : AwxTemplateType.valueOf(awxConfig.getSelfTestTemplateType()))
                .selfTestEnabled(awxConfig.getSelfTestEnabled())
                .build();
    }

    /**
     * Creates a new AWX configuration entry from the supplied data.
     * <p>
     * The API password is mandatory and is stored using the configured encryption passphrase
     * (encrypted in the database via pgcrypto). If optional capacity or rate limit values are
     * not provided, default values are applied.
     *
     * @param awxConfigDTO the AWX configuration data to persist
     * @throws IllegalArgumentException if no API password is supplied
     */
    @Transactional
    public void createAwxConfigEntry(final AwxConfigDTO awxConfigDTO) {
        if (awxConfigDTO.apiPassword() == null || awxConfigDTO.apiPassword().isBlank()) {
            throw new IllegalArgumentException("AWX configuration cannot be created without an API password.");
        }
        awxConfigRepository.insertConfig(
                awxConfigDTO.apiDescription(),
                awxConfigDTO.apiUsername(),
                awxConfigDTO.apiPassword(),
                encryptionProperties.getPassphrase(),
                awxConfigDTO.apiEndpoint(),
                awxConfigDTO.enabled(),
                awxConfigDTO.maxJobsPerMinute() != null ? awxConfigDTO.maxJobsPerMinute() : DEFAULT_MAX_JOBS_PER_MINUTE,
                awxConfigDTO.capacityGreedinessPct() != null ? awxConfigDTO.capacityGreedinessPct() : DEFAULT_CAPACITY_GREEDINESS_PCT,
                awxConfigDTO.syntheticPerJobCapacity() != null ? awxConfigDTO.syntheticPerJobCapacity() : DEFAULT_SYNTHETIC_PER_JOB_CAPACITY,
                awxConfigDTO.mcmpAwxOrganizationId(),
                awxConfigDTO.selfTestTemplateId(),
                awxConfigDTO.selfTestTemplateType() != null
                        ? awxConfigDTO.selfTestTemplateType().name()
                        : AwxTemplateType.template.name(),
                awxConfigDTO.selfTestEnabled()
        );
    }

    /**
     * Updates an existing AWX configuration entry.
     * <p>
     * The supplied DTO must contain the identifier of an existing AWX configuration.
     * If a non-null API password is provided, the stored password is updated using the configured encryption passphrase.
     * All other updatable fields are mapped onto the managed entity and persisted when the transaction commits.
     *
     * @param awxConfigDTO the AWX configuration data to apply to the existing entry; must contain a non-null ID
     * @throws IllegalArgumentException if the DTO ID is null or no AWX configuration exists for the given ID
     */
    @Transactional
    public void updateAwxConfigEntry(final AwxConfigDTO awxConfigDTO) {
        if (awxConfigDTO.id() == null) {
            throw new IllegalArgumentException("AWX configuration cannot be updated without an ID.");
        }
        if (awxConfigDTO.apiPassword() != null) {
            // clearAutomatically on the repository method drops the stale persistence context,
            // so the entity loaded below already contains the freshly encrypted password and version.
            awxConfigRepository.updatePassword(awxConfigDTO.id(), awxConfigDTO.apiPassword(), encryptionProperties.getPassphrase());
        }
        final AwxConfig awxConfig = awxConfigRepository.findById(awxConfigDTO.id()).orElseThrow(
                () -> new IllegalArgumentException("AWX configuration with ID " + awxConfigDTO.id() + " does not exist."));

        awxConfigMapper.updateEntity(awxConfigDTO, awxConfig);
        // no save() needed: the entity is managed, Hibernate flushes the changes on commit.
        // save(awxConfig) would be a no-op merge and can be omitted.
    }

    /**
     * Deletes the AWX configuration entry with the specified ID if it is not linked to any action.
     *
     * @param id the ID of the AWX configuration entry to delete
     * @throws IllegalArgumentException if the AWX configuration entry is linked to an action
     */
    @Transactional
    public void deleteAwxConfigEntry(final Long id) {
        if (!awxConfigRepository.existsById(id)) {
            throw new IllegalArgumentException("AWX configuration with ID " + id + " does not exist.");
        }
        if (actionRepository.findByAwxConfig_Id(id).length == 0) {
            awxConfigRepository.deleteById(id);
        } else {
            throw new IllegalArgumentException("Cannot be deleted because it is linked to an action.");
        }
    }
}
