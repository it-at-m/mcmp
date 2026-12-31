package de.muenchen.mcmp.snowConfig;

import jakarta.validation.Valid;
import lombok.AllArgsConstructor;
import org.springframework.http.HttpStatus;
import org.springframework.security.access.prepost.PreAuthorize;
import org.springframework.web.bind.annotation.*;

import java.util.List;

@RestController
@AllArgsConstructor
@RequestMapping(value = "/snowConfig")
public class SnowConfigController {

    private final SnowConfigService snowConfigService;

    @PreAuthorize("hasRole('ROLE_ADMIN')")
    @GetMapping
    public List<SnowConfigDTO> getSnowConfigs() {
        return snowConfigService.getSnowConfigs();
    }

    // read-only list for the action form; the mapper never exposes the secret
    @PreAuthorize("hasRole('ROLE_ADMIN')")
    @GetMapping("/enabled")
    public List<SnowConfigDTO> getEnabledSnowConfigs() {
        return snowConfigService.getEnabledSnowConfigs();
    }

    @PreAuthorize("hasRole('ROLE_ADMIN')")
    @PostMapping
    @ResponseStatus(HttpStatus.CREATED)
    public void create(@Valid @RequestBody final SnowConfigDTO snowConfigDTO){
        snowConfigService.createSnowConfigEntry(snowConfigDTO);
    }

    @PreAuthorize("hasRole('ROLE_ADMIN')")
    @PutMapping
    public void update(@Valid @RequestBody final SnowConfigDTO snowConfigDTO)
    {
        snowConfigService.updateSnowConfigEntry(snowConfigDTO);
    }

    @PreAuthorize("hasRole('ROLE_ADMIN')")
    @DeleteMapping(path = "/{id}")
    public void delete(@PathVariable("id") Long id)
    {
        snowConfigService.deleteSnowConfigEntry(id);
    }
}
