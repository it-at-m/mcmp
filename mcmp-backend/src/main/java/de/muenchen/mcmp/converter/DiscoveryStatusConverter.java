package de.muenchen.mcmp.converter;

import de.muenchen.mcmp.types.DiscoveryStatus;
import jakarta.persistence.AttributeConverter;
import jakarta.persistence.Converter;

import java.util.Locale;

@Converter
public class DiscoveryStatusConverter implements AttributeConverter<DiscoveryStatus, String> {

    @Override
    public String convertToDatabaseColumn(final DiscoveryStatus attribute) {
        return attribute == null ? null : attribute.name().toLowerCase(Locale.ROOT);
    }

    @Override
    public DiscoveryStatus convertToEntityAttribute(final String dbData) {
        return dbData == null ? null : DiscoveryStatus.valueOf(dbData.toUpperCase(Locale.ROOT));
    }
}