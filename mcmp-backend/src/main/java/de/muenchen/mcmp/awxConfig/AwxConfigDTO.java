package de.muenchen.mcmp.awxConfig;

import de.muenchen.mcmp.action.AwxTemplateType;
import jakarta.validation.constraints.Max;
import jakarta.validation.constraints.Min;
import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.Size;
import lombok.Builder;

@Builder
public record AwxConfigDTO(
        Long id,
        @Size(max = 100) String apiDescription,
        @NotBlank @Size(max = 100) String apiUsername,
        String apiPassword,
        @NotBlank @Size(max = 500) String apiEndpoint,
        boolean enabled,
        @Min(1) @Max(1000) Integer maxJobsPerMinute,
        @Min(1) @Max(100) Integer capacityGreedinessPct,
        @Min(1) @Max(100) Integer syntheticPerJobCapacity,
        @Min(1) Integer mcmpAwxOrganizationId,
        @Min(1) Integer selfTestTemplateId,
        AwxTemplateType selfTestTemplateType,
        boolean selfTestEnabled
) {}
