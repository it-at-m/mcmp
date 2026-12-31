package de.muenchen.mcmp.snowConfig;

import de.muenchen.mcmp.action.ActionRepository;
import de.muenchen.mcmp.configuration.EncryptionProperties;
import jakarta.transaction.Transactional;
import lombok.AllArgsConstructor;
import org.springframework.stereotype.Service;

import java.util.List;

@Service
@AllArgsConstructor
public class SnowConfigService {

    private final SnowConfigRepository snowConfigRepository;
    private final ActionRepository actionRepository;
    private final SnowConfigMapper snowConfigMapper;
    private final EncryptionProperties encryptionProperties;

    // get all snow config entries
    public List<SnowConfigDTO> getSnowConfigs() {
        return snowConfigMapper.toDTOs(snowConfigRepository.findAll());
    }

    // get only active snow config entries, used to populate the action form
    public List<SnowConfigDTO> getEnabledSnowConfigs() {
        return snowConfigMapper.toDTOs(snowConfigRepository.findAllEnabled());
    }

    // create snow entry
    @Transactional
    public void createSnowConfigEntry(final SnowConfigDTO snowConfigDTO) {
        // the default flag is independent of the operational enabled state
        final boolean isDefault = Boolean.TRUE.equals(snowConfigDTO.isDefault());
        if (isDefault) {
            snowConfigRepository.clearDefaultFlag();
        }
        snowConfigRepository.insertConfig(
                snowConfigDTO.apiDescription(),
                snowConfigDTO.apiClientAuthUrl(),
                snowConfigDTO.apiClientId(),
                snowConfigDTO.apiClientSecret(),
                encryptionProperties.getPassphrase(),
                snowConfigDTO.apiEndpoint(),
                snowConfigDTO.enabled(),
                snowConfigDTO.proxy(),
                snowConfigDTO.useProxy(),
                isDefault,
                snowConfigDTO.maxJobsPerMinute() != null ? snowConfigDTO.maxJobsPerMinute() : 20
        );
    }

    // update snow entry
    @Transactional
    public void updateSnowConfigEntry(final SnowConfigDTO snowConfigDTO)
    {
        final SnowConfig snowConfigToUpdate = snowConfigRepository.findById(snowConfigDTO.id()).orElseThrow(
                () -> new IllegalArgumentException("SNOW-Konfiguration mit ID " + snowConfigDTO.id() + " existiert nicht."));

        final boolean wasDefault = Boolean.TRUE.equals(snowConfigToUpdate.getIsDefault());
        // null means "keep current flag", relevant for clients that do not send the field.
        // Deactivating a configuration is always allowed and must NOT reset the default flag.
        final boolean isDefault = snowConfigDTO.isDefault() != null ? snowConfigDTO.isDefault() : wasDefault;

        if (snowConfigDTO.apiClientSecret() != null){
            snowConfigRepository.updateSecret(snowConfigDTO.id(), snowConfigDTO.apiClientSecret(), encryptionProperties.getPassphrase());
        }
        if (isDefault && !wasDefault) {
            // release the unique default flag from the previously default configuration
            snowConfigRepository.clearDefaultFlag();
        }
        final SnowConfig updatedSnowConfig =  snowConfigMapper.toEntity(snowConfigDTO);
        snowConfigToUpdate.setApiDescription(updatedSnowConfig.getApiDescription());
        snowConfigToUpdate.setApiEndpoint(updatedSnowConfig.getApiEndpoint());
        snowConfigToUpdate.setEnabled(updatedSnowConfig.isEnabled());
        snowConfigToUpdate.setProxy(updatedSnowConfig.getProxy());
        snowConfigToUpdate.setApiClientAuthUrl(updatedSnowConfig.getApiClientAuthUrl());
        snowConfigToUpdate.setApiClientId(updatedSnowConfig.getApiClientId());
        snowConfigToUpdate.setUseProxy(updatedSnowConfig.isUseProxy());
        snowConfigToUpdate.setIsDefault(isDefault);
        snowConfigToUpdate.setMaxJobsPerMinute(updatedSnowConfig.getMaxJobsPerMinute() != null
                ? updatedSnowConfig.getMaxJobsPerMinute()
                : snowConfigToUpdate.getMaxJobsPerMinute());

        snowConfigRepository.save(snowConfigToUpdate);
    }

    // delete snow entry
    public void  deleteSnowConfigEntry(Long id)
    {
        if (actionRepository.findBySnowConfig_Id(id).length == 0){
            snowConfigRepository.deleteById(id);
        }
        else {
            throw new IllegalArgumentException("Can not be deleted because it is linked to an action.");
        }
    }
}
