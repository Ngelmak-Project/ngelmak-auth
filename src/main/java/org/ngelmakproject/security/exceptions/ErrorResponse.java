package org.ngelmakproject.security.exceptions;

public record ErrorResponse(
    String errorCode,
    String message,
    Long timestamp
) {
}