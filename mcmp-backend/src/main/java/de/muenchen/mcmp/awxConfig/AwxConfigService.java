package de.muenchen.mcmp.awxConfig;

import de.muenchen.mcmp.action.ActionRepository;
import de.muenchen.mcmp.action.AwxTemplateType;
import de.muenchen.mcmp.configuration.EncryptionProperties;
import lombok.AllArgsConstructor;
import org.springframework.stereotype.Service;

import java.util.List;

@Service
@AllArgsConstructor
public class AwxConfigService {

    private final AwxConfigRepository awxConfigRepository;
    private final ActionRepository actionRepository;
    private final AwxConfigMapper awxConfigMapper;
    private final EncryptionProperties encryptionProperties;

    // get all awx config entries
    public List<AwxConfigDTO> getAwxConfigs() {
        return awxConfigMapper.toDTOs(awxConfigRepository.findAll());
    }

    public AwxConfigDTO getAwxDecrypted(final Long id) {
        final AwxConfigWithDecryptedPassword awxConfig = awxConfigRepository.findByIdDecrypted(id, encryptionProperties.getPassphrase());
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

    // create awx entry
    public void createAwxConfigEntry(final AwxConfigDTO awxConfigDTO) {
        //awxConfigRepository.save(awxConfigMapper.toEntity(awxConfigDTO));
        awxConfigRepository.insertConfig(
                awxConfigDTO.apiDescription(),
                awxConfigDTO.apiUsername(),
                awxConfigDTO.apiPassword(),
                encryptionProperties.getPassphrase(),
                awxConfigDTO.apiEndpoint(),
                awxConfigDTO.enabled(),
                awxConfigDTO.maxJobsPerMinute() != null ? awxConfigDTO.maxJobsPerMinute() : 20,
                awxConfigDTO.capacityGreedinessPct() != null ? awxConfigDTO.capacityGreedinessPct() : 80,
                awxConfigDTO.syntheticPerJobCapacity() != null ? awxConfigDTO.syntheticPerJobCapacity() : 10,
                awxConfigDTO.mcmpAwxOrganizationId(),
                awxConfigDTO.selfTestTemplateId(),
                awxConfigDTO.selfTestTemplateType() != null
                        ? awxConfigDTO.selfTestTemplateType().name()
                        : AwxTemplateType.template.name(),
                awxConfigDTO.selfTestEnabled()
        );
    }

    // update awx entry
    public void updateAwxConfigEntry(final AwxConfigDTO awxConfigDTO)
    {
        if (awxConfigDTO.apiPassword() != null){
            awxConfigRepository.updatePassword(awxConfigDTO.id(), awxConfigDTO.apiPassword(), encryptionProperties.getPassphrase());
        }
        AwxConfig awxConfigToUpdate = awxConfigRepository.findById(awxConfigDTO.id()).orElseThrow(
                () -> new IllegalArgumentException("AWX-Konfiguration mit ID " + awxConfigDTO.id() + " existiert nicht."));
        AwxConfig updatedAwxConfig =  awxConfigMapper.toEntity(awxConfigDTO);
        updatedAwxConfig.setVersion(awxConfigToUpdate.getVersion());
        updatedAwxConfig.setId(awxConfigToUpdate.getId());
        updatedAwxConfig.setApiPasswordEncrypted(awxConfigToUpdate.getApiPasswordEncrypted());

        if (updatedAwxConfig.getMaxJobsPerMinute() == null) {
            updatedAwxConfig.setMaxJobsPerMinute(awxConfigToUpdate.getMaxJobsPerMinute());
        }
        if (updatedAwxConfig.getCapacityGreedinessPct() == null) {
            updatedAwxConfig.setCapacityGreedinessPct(awxConfigToUpdate.getCapacityGreedinessPct());
        }
        if (updatedAwxConfig.getSyntheticPerJobCapacity() == null) {
            updatedAwxConfig.setSyntheticPerJobCapacity(awxConfigToUpdate.getSyntheticPerJobCapacity());
        }
        if (updatedAwxConfig.getSelfTestTemplateType() == null) {
            updatedAwxConfig.setSelfTestTemplateType(awxConfigToUpdate.getSelfTestTemplateType());
        }

        awxConfigRepository.save(updatedAwxConfig);
    }

    // delete awx entry
    public void  deleteAwxConfigEntry(Long id)
    {

        if (actionRepository.findByAwxConfig_Id(id).length == 0){
            awxConfigRepository.deleteById(id);
        }
        else {
            throw new IllegalArgumentException("Can not be deleted because it is linked to an action.");
        }
    }
}
