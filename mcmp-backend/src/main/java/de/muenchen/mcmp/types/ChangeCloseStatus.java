package de.muenchen.mcmp.types;

public enum ChangeCloseStatus {

    NOT_CLOSED("not_closed"),
    SUCCESSFUL("successful"),
    FAILED("failed"),
    CANCELED("canceled"),
    REJECTED("rejected"),
    SKIPPED("skipped"),
    UNKNOWN("unknown");

    private final String value;

    ChangeCloseStatus(final String value) {
        this.value = value;
    }

    public String getValue() {
        return value;
    }

    public static ChangeCloseStatus fromValue(final String value) {
        for (ChangeCloseStatus status : values()) {
            if (status.value.equalsIgnoreCase(value)) {
                return status;
            }
        }
        throw new IllegalArgumentException("Unbekannter ChangeCloseStatus: " + value);
    }
}