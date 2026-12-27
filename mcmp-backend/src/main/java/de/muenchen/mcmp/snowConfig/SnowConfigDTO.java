package de.muenchen.mcmp.snowConfig;

import com.fasterxml.jackson.annotation.JsonProperty;
import jakarta.validation.constraints.Max;
import jakarta.validation.constraints.Min;
import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.Size;
import lombok.Builder;

@Builder
public record SnowConfigDTO(
        Long id,

        @Size(max = 100)
        String apiDescription,

        @NotBlank @Size(max = 100)
        String apiClientAuthUrl,

        @NotBlank @Size(max = 100)
        String apiClientId,

        String apiClientSecret,

        @NotBlank @Size(max = 500)
        String apiEndpoint,
        boolean enabled,

        @NotBlank @Size(max = 500)
        String proxy,

        boolean useProxy,

        @Min(1) @Max(1000)
        Integer maxJobsPerMinute,

        @JsonProperty("isDefault")
        Boolean isDefault
) {
}
