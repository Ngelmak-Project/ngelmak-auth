package org.ngelmakproject.security;

import java.io.IOException;

import org.ngelmakproject.security.exceptions.TokenExpiredException;
import org.ngelmakproject.security.exceptions.UnauthorizedException;
import org.ngelmakproject.web.rest.dto.ErrorResponse;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.http.HttpHeaders;
import org.springframework.http.HttpStatus;
import org.springframework.http.MediaType;
import org.springframework.security.authentication.UsernamePasswordAuthenticationToken;
import org.springframework.security.core.authority.SimpleGrantedAuthority;
import org.springframework.security.core.context.SecurityContextHolder;
import org.springframework.security.web.util.matcher.RequestMatcher;
import org.springframework.stereotype.Component;
import org.springframework.web.filter.OncePerRequestFilter;

import com.fasterxml.jackson.databind.ObjectMapper;

import jakarta.servlet.FilterChain;
import jakarta.servlet.ServletException;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;

/**
 * Custom filter that intercepts HTTP requests to validate JWT tokens using
 * JJWT.
 * If the token is valid, it sets the authenticated user into Spring Security's
 * context.
 */
@Component
public class JwtAuthenticationFilter extends OncePerRequestFilter {

    private static final Logger log = LoggerFactory.getLogger(JwtAuthenticationFilter.class);

    private final JwtUtil jwtUtil;
    private final RequestMatcher publicEndpointsMatcher;
    private final ObjectMapper objectMapper;

    public JwtAuthenticationFilter(JwtUtil jwtUtil, RequestMatcher publicEndpointsMatcher, ObjectMapper objectMapper) {
        this.jwtUtil = jwtUtil;
        this.publicEndpointsMatcher = publicEndpointsMatcher;
        this.objectMapper = objectMapper;

    }

    /**
     * Skip filter for public endpoints that don't require authentication.
     */
    @Override
    protected boolean shouldNotFilter(HttpServletRequest request) {
        return publicEndpointsMatcher.matches(request);
    }

    /**
     * Validates JWT token and sets authentication in security context.
     * Responds with appropriate error if token is invalid/expired.
     */
    @Override
    protected void doFilterInternal(HttpServletRequest request, HttpServletResponse response,
            FilterChain filterChain) throws ServletException, IOException {
        try {
            String token = extractBearerToken(request);
            if (token != null) {
                // Validate token and extract principal
                UserPrincipal principal = jwtUtil.validateToken(token);
                setAuthentication(principal);
                log.debug("User authenticated: {}", principal.login());
            }
            filterChain.doFilter(request, response);
        } catch (TokenExpiredException ex) {
            sendError(response, "TOKEN_EXPIRED", "Your session has expired. Please log in again.");
        } catch (UnauthorizedException ex) {
            sendError(response, "UNAUTHORIZED", "Invalid credentials or token.");
        } catch (Exception ex) {
            log.error("Authentication failed", ex);
            sendError(response, "AUTHENTICATION_ERROR", "Authentication failed. Please try again.");
        }
    }

    /**
     * Extracts JWT token from Authorization header.
     * 
     * @param request HTTP request
     * @return JWT token or null if not present/invalid format
     */
    private String extractBearerToken(HttpServletRequest request) {
        String header = request.getHeader(HttpHeaders.AUTHORIZATION);
        // Token must start with "Bearer " prefix
        return (header != null && header.startsWith("Bearer ")) ? header.substring(7) : null;
    }

    /**
     * Creates authentication token and sets it in SecurityContext.
     * 
     * @param principal authenticated user principal
     */
    private void setAuthentication(UserPrincipal principal) {
        // Convert string authorities to GrantedAuthority objects
        var authorities = principal.authorities().stream()
                .map(SimpleGrantedAuthority::new)
                .toList();
        var auth = new UsernamePasswordAuthenticationToken(principal, null, authorities);
        SecurityContextHolder.getContext().setAuthentication(auth);
    }

    /**
     * Sends standardized 401 error response.
     * 
     * @param response HTTP response
     * @param code     error code identifier
     * @param message  user-friendly error message
     */
    private void sendError(HttpServletResponse response, String code, String message)
            throws IOException {
        response.setStatus(HttpStatus.UNAUTHORIZED.value());
        response.setContentType(MediaType.APPLICATION_JSON_VALUE);
        var error = new ErrorResponse(code, message, System.currentTimeMillis());
        response.getWriter().write(objectMapper.writeValueAsString(error));
    }
}
