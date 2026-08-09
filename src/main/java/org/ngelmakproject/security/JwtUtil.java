package org.ngelmakproject.security;

import java.time.Instant;
import java.time.temporal.ChronoUnit;
import java.util.Base64;
import java.util.Date;
import java.util.Set;
import java.util.stream.Collectors;

import javax.crypto.SecretKey;

import org.ngelmakproject.domain.Authority;
import org.ngelmakproject.domain.User;
import org.ngelmakproject.web.rest.errors.TokenExpiredException;
import org.ngelmakproject.web.rest.errors.UnauthorizedException;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.stereotype.Component;

import io.jsonwebtoken.Claims;
import io.jsonwebtoken.ExpiredJwtException;
import io.jsonwebtoken.JwtException;
import io.jsonwebtoken.Jwts;
import io.jsonwebtoken.security.Keys;

/**
 * Utility class for generating and validating JWT tokens using JJWT 0.9.1.
 */
@Component
public class JwtUtil {

	private static final Logger log = LoggerFactory.getLogger(JwtUtil.class);

	private final SecretKey secretKey;

	public JwtUtil(@Value("${jwt-secret-key}") String secret) {
		SecretKey key = null;

		try {
			byte[] decoded = Base64.getDecoder().decode(secret);
			key = Keys.hmacShaKeyFor(decoded);
		} catch (Exception ex) {
			// Beautiful log instead of exception
			log.error("❌ Invalid JWT secret key: the provided value is not valid Base64. " +
					"Please update 'jwt-secret-key' with a proper Base64-encoded value.");
		}

		this.secretKey = key;
	}

	/**
	 * Generates a JWT token with subject and custom authorities claim.
	 * 
	 * @param username    Subject of the token (typically the user's username or
	 *                    username)
	 * @param authorities Set of roles or permissions
	 * @return Signed JWT token as a String
	 */
	public String generateAccessToken(User user) {
		long now = System.currentTimeMillis();
		return Jwts.builder().subject(user.getId().toString())
				.claim("login", user.getLogin())
				.claim("firstName", user.getFirstName())
				.claim("lastName", user.getLastName())
				.claim("email", user.getEmail())
				.claim("authorities",
						user.getAuthorities().stream().map(Authority::getName).collect(Collectors.joining(",")))
				// .issuedAt(new Date(now)).expiration(Date.from(Instant.now().plus(24,
				// ChronoUnit.HOURS)))
				.issuedAt(new Date(now)).expiration(Date.from(Instant.now().plus(1, ChronoUnit.HOURS)))
				.signWith(secretKey)
				.compact();
	}

	/**
	 * Validates the JWT token and returns the UserPrincipal.
	 * 
	 * @param token JWT token to validate
	 * @exception TokenExpiredException if the token has expired
	 * @exception UnauthorizedException if the token is invalid for any other reason
	 * @return UserPrincipal extracted from the token
	 */
	public UserPrincipal validateToken(String token) {
		try {
			Claims claims = Jwts.parser()
					.verifyWith(secretKey)
					.build()
					.parseSignedClaims(token)
					.getPayload();

			// Parse comma-separated authorities into a set
			String authoritiesStr = claims.get("authorities", String.class);
			Set<String> roles = (authoritiesStr != null && !authoritiesStr.isEmpty())
					? Set.of(authoritiesStr.split(","))
					: Set.of();

			return new UserPrincipal(
					Long.parseLong(claims.getSubject()),
					claims.get("login", String.class),
					claims.get("firstName", String.class),
					claims.get("lastName", String.class),
					claims.get("email", String.class),
					roles);
		} catch (ExpiredJwtException e) {
			throw new TokenExpiredException("Token has expired");
		} catch (JwtException | IllegalArgumentException e) {
			// All JWT parsing errors are treated as invalid token
			throw new UnauthorizedException("Invalid token");
		}
	}
}