package de.muenchen.mcmp.awxConfig;

import org.mapstruct.*;

import java.util.List;

@Mapper(componentModel = "spring")
public interface AwxConfigMapper {

    @Named("toDTO")
    @Mapping(target = "apiPassword", ignore = true)
    AwxConfigDTO toDTO(final AwxConfig awxConfig);

    @IterableMapping(qualifiedByName = "toDTO")
    List<AwxConfigDTO> toDTOs(final List<AwxConfig> awxConfigs);

    @Mapping(target = "id", ignore = true)
    @Mapping(target = "version", ignore = true)
    @Mapping(target = "createdAt", ignore = true)
    @Mapping(target = "updatedAt", ignore = true)
    @Mapping(target = "apiPasswordEncrypted", ignore = true)
    AwxConfig toEntity(final AwxConfigDTO awxConfigDTO);

    @BeanMapping(nullValuePropertyMappingStrategy = NullValuePropertyMappingStrategy.IGNORE)
    @Mapping(target = "id", ignore = true)
    @Mapping(target = "version", ignore = true)
    @Mapping(target = "createdAt", ignore = true)
    @Mapping(target = "updatedAt", ignore = true)
    @Mapping(target = "apiPasswordEncrypted", ignore = true)
    void updateEntity(final AwxConfigDTO awxConfigDTO, @MappingTarget final AwxConfig awxConfig);
}

