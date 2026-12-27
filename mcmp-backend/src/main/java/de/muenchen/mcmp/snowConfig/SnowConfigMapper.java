package de.muenchen.mcmp.snowConfig;

import org.mapstruct.Mapper;
import org.mapstruct.Mapping;

import java.util.List;

@Mapper(componentModel = "spring")
public interface SnowConfigMapper {

    @Mapping(target = "apiClientSecret", ignore = true)
    @Mapping(target = "isDefault", expression = "java(Boolean.TRUE.equals(snowConfig.getIsDefault()))")
    SnowConfigDTO toDTO(final SnowConfig snowConfig);

    List<SnowConfigDTO> toDTOs(final List<SnowConfig> snowConfigs);

    @Mapping(target = "id", ignore = true)
    @Mapping(target = "version", ignore = true)
    @Mapping(target = "createdAt", ignore = true)
    @Mapping(target = "updatedAt", ignore = true)
    @Mapping(target = "apiClientSecretEncrypted", ignore = true)
    @Mapping(target = "isDefault", expression = "java(snowConfigDTO.isDefault())")
    SnowConfig toEntity(final SnowConfigDTO snowConfigDTO);
}