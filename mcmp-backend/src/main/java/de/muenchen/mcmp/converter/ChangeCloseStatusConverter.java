package de.muenchen.mcmp.converter;

import de.muenchen.mcmp.types.ChangeCloseStatus;
import jakarta.persistence.AttributeConverter;
import jakarta.persistence.Converter;

@Converter(autoApply = false)
public class ChangeCloseStatusConverter implements AttributeConverter<ChangeCloseStatus, String> {

    @Override
    public String convertToDatabaseColumn(final ChangeCloseStatus attribute) {
        return attribute == null ? null : attribute.getValue();
    }

    @Override
    public ChangeCloseStatus convertToEntityAttribute(final String dbData) {
        return dbData == null ? null : ChangeCloseStatus.fromValue(dbData);
    }
}