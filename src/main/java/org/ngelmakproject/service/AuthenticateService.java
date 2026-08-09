package org.ngelmakproject.service;

import java.time.Duration;
import java.time.Instant;
import java.time.temporal.ChronoUnit;
import java.util.Optional;
import java.util.Set;

import org.ngelmakproject.domain.Authority;
import org.ngelmakproject.domain.ContactMessage;
import org.ngelmakproject.domain.RefreshToken;
import org.ngelmakproject.domain.User;
import org.ngelmakproject.repository.ContactMessageRepository;
import org.ngelmakproject.repository.UserRepository;
import org.ngelmakproject.security.AuthoritiesConstants;
import org.ngelmakproject.security.JwtUtil;
import org.ngelmakproject.security.RefreshTokenService;
import org.ngelmakproject.web.rest.dto.AuthenticationResponse;
import org.ngelmakproject.web.rest.dto.LoginRequestDTO;
import org.ngelmakproject.web.rest.dto.RegisterRequestDTO;
import org.ngelmakproject.web.rest.errors.EmailAlreadyUsedException;
import org.ngelmakproject.web.rest.errors.LoginAlreadyUsedException;
import org.ngelmakproject.web.rest.errors.UserAlreadyActivatedException;
import org.ngelmakproject.web.rest.errors.UserBlockedException;
import org.ngelmakproject.web.rest.errors.UserNotActivatedException;
import org.ngelmakproject.web.rest.errors.UserNotFoundException;
import org.ngelmakproject.web.rest.util.RandomUtil;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.security.crypto.password.PasswordEncoder;
import org.springframework.stereotype.Service;

import io.jsonwebtoken.JwtException;

/**
 * Service class for managing users.
 */
@Service
public class AuthenticateService {

    private static final Logger log = LoggerFactory.getLogger(AuthenticateService.class);

    private final JwtUtil jwtUtil;
    private final UserRepository userRepository;
    private final PasswordEncoder passwordEncoder;
    private final RefreshTokenService refreshTokenService;
    private final ContactMessageRepository contactMessageRepository;

    public AuthenticateService(JwtUtil jwtUtil, UserRepository userRepository, PasswordEncoder passwordEncoder,
            RefreshTokenService refreshTokenService,
            ContactMessageRepository contactMessageRepository) {
        this.jwtUtil = jwtUtil;
        this.userRepository = userRepository;
        this.passwordEncoder = passwordEncoder;
        this.refreshTokenService = refreshTokenService;
        this.contactMessageRepository = contactMessageRepository;
    }

    /**
     * Registers a new user in the system.
     *
     * <p>
     * This method performs the following key operations:
     * <ul>
     * <li>Validates that the login and email are unique</li>
     * <li>Creates a new user with an encrypted password</li>
     * <li>Sets initial user state as inactive</li>
     * <li>Generates an activation key</li>
     * <li>Assigns default user authority</li>
     * </ul>
     *
     * @param userDTO The data transfer object containing user registration details
     * @return The newly created and saved User entity
     *
     * @throws LoginAlreadyUsedException If the provided login is already in use
     * @throws EmailAlreadyUsedException If the provided email is already registered
     */
    public User register(RegisterRequestDTO userDTO) {
        // Log the registration request for debugging
        log.debug("Request to register a new User : {}", userDTO);

        // Check if login is already taken
        if (userRepository.findOneByLoginIgnoreCase(userDTO.login().toLowerCase()).isPresent()) {
            throw new LoginAlreadyUsedException();
        }

        // Check if email is already registered
        if (userRepository.findOneByEmailIgnoreCase(userDTO.email()).isPresent()) {
            throw new EmailAlreadyUsedException();
        }

        // Create a new user entity
        User newUser = new User();
        // Encrypt the user's password
        String encryptedPassword = passwordEncoder.encode(userDTO.password());
        // Set login (converted to lowercase to ensure uniqueness)
        newUser.setLogin(userDTO.login().trim().toLowerCase());
        // Set email (converted to lowercase to ensure uniqueness)
        newUser.setEmail(userDTO.email().trim().toLowerCase());
        // Set encrypted password
        newUser.setPassword(encryptedPassword);
        newUser.setDarkModeEnabled(true);
        // Set user language preference
        newUser.setLangKey(userDTO.langKey());
        // Initially set user as inactive
        newUser.setActivated(false);
        // Generate a unique activation key
        newUser.setActivationKey(RandomUtil.generateKey());
        newUser.setActivationDate(Instant.now());
        newUser.setCreatedDate(Instant.now());
        // Assign default user authority
        var defaultAuthority = new Authority();
        defaultAuthority.setName(AuthoritiesConstants.USER);
        Set<Authority> authorities = Set.of(defaultAuthority);
        newUser.setAuthorities(authorities);
        // Save the new user to the database
        newUser = userRepository.save(newUser);

        log.debug("Created Information for User: {}\n With activation key: {}", newUser, newUser.getActivationKey());
        return newUser;
    }

    /**
     * Authenticates a user and issues access and refresh tokens.
     * Returns empty if credentials are invalid.
     *
     * @param loginRequestDTO the login request containing login and password
     * @return an Optional containing the authentication response, or empty if
     *         authentication fails
     */
    public Optional<AuthenticationResponse> authenticate(LoginRequestDTO loginRequestDTO) {
        log.debug("Authenticating user: {}", loginRequestDTO.login());

        return userRepository
                .findOneByEmailIgnoreCaseOrLoginIgnoreCase(loginRequestDTO.login(), loginRequestDTO.login())
                .map(user -> {
                    if (!user.isActivated())
                        throw new UserNotActivatedException();
                    if (user.isBlocked())
                        throw new UserBlockedException();
                    return user;
                })
                .filter(user -> passwordEncoder.matches(loginRequestDTO.password(), user.getPassword()))
                .map(user -> {
                    String accessToken = jwtUtil.generateAccessToken(user);
                    Duration ttl = loginRequestDTO.rememberMe()
                            ? Duration.ofDays(30)
                            : Duration.ofDays(7);
                    RefreshToken rt = refreshTokenService.create(user, ttl);
                    return new AuthenticationResponse(user.getId(), accessToken, rt);
                });
    }

    /**
     * Refreshes an access token using the provided refresh token.
     * Returns empty if the refresh token cannot be rotated or the user cannot be
     * loaded.
     *
     * @param refreshToken the refresh token string provided by the client
     * @return an Optional containing the new authentication response, or empty if
     *         refresh fails
     */
    public Optional<AuthenticationResponse> refreshToken(String refreshToken) {
        log.debug("Refreshing token: {}", refreshToken);

        return refreshTokenService.rotate(refreshToken, Duration.ofDays(7))
                .flatMap(rt -> userRepository.findById(rt.getUser().getId())
                        .map(user -> {
                            String accessToken = jwtUtil.generateAccessToken(user);
                            return new AuthenticationResponse(user.getId(), accessToken, rt);
                        }));
    }

    /**
     * Revokes a refresh token, preventing its further use.
     *
     * @param refreshToken the refresh token string to be revoked
     */
    public void revokeRefreshTokens(String refreshToken) {
        log.debug("Revoking refresh token: {}", refreshToken);
        refreshTokenService.revoke(refreshToken);
    }

    /**
     * Activates a user account using the provided activation key.
     *
     * <p>
     * This method performs the following steps:
     * <ul>
     * <li>Looks up a user associated with the given activation key.</li>
     * <li>Validates that the activation key has not expired
     * (maximum validity: 5 days from generation).</li>
     * <li>If valid, activates the user account and clears the activation key.</li>
     * <li>If the key is missing, invalid, or expired, a
     * {@link UserNotFoundException} is thrown.</li>
     * </ul>
     *
     * <p>
     * This ensures that activation links cannot be reused indefinitely and that
     * expired activation attempts fail securely.
     *
     * @param key the temporary activation key sent to the user
     * @return the activated user
     * @throws UserNotFoundException if the key is invalid, expired, or no user
     *                               matches it
     */
    public User activateUserByKey(String key) {
        log.debug("Activating user with key {}", key);
        return userRepository
                .findOneByActivationKey(key)
                .filter(user -> user.getActivationDate() != null &&
                        user.getActivationDate().isAfter(Instant.now().minus(5, ChronoUnit.DAYS)))
                .map(user -> {
                    user.setActivated(true);
                    user.setActivationKey(null);
                    user.setActivationDate(null);
                    log.debug("Activated user: {}", user);
                    return userRepository.save(user);
                })
                .orElseThrow(UserNotFoundException::new);
    }

    /**
     * Resends the activation email to the user with the specified email address.
     *
     * @param email the email address of the user
     * @throws UserAlreadyActivatedException if the user is already activated.
     */
    public Optional<User> resendActivation(String email) {
        log.debug("Request to resend activation email for {}", email);
        return userRepository
                .findOneByEmailIgnoreCase(email) // Only resend if the user exists and is not activated
                .map(user -> {
                    if (user.isActivated()) {
                        throw new UserAlreadyActivatedException();
                    }
                    boolean hasValidKey = user.getActivationKey() != null &&
                            user.getActivationDate() != null &&
                            user.getActivationDate().isAfter(Instant.now().minus(5, ChronoUnit.DAYS));

                    if (hasValidKey) {
                        log.debug("Reusing existing activation key {} for user {}", user.getActivationKey(), email);
                    } else {
                        user.setActivationKey(RandomUtil.generateKey());
                        user.setActivationDate(Instant.now());
                        log.debug("Generated new activation key for user {}: {}", email, user.getActivationKey());
                    }
                    userRepository.save(user);
                    return user;
                });
    }

    /**
     * Initiates a password reset request for the given user email.
     *
     * <p>
     * This method behaves as follows:
     * <ul>
     * <li>If the user exists and is activated, and an existing reset key is still
     * valid
     * (generated within the last 30 minutes), the same key is reused and its
     * validity
     * is effectively extended.</li>
     * <li>If no valid reset key exists, a new one is generated and
     * timestamped.</li>
     * <li>If the email does not correspond to an activated user, nothing
     * happens.</li>
     * </ul>
     *
     * <p>
     * This approach avoids generating multiple reset keys for repeated requests
     * within a
     * short period, prevents invalidating links the user may already have received,
     * and
     * ensures a consistent and user‑friendly reset flow.
     *
     * @param email the email address of the user requesting a password reset
     */
    public Optional<User> requestPasswordReset(String email) {
        log.debug("Request to reset user with email {}", email);
        return userRepository
                .findOneByEmailIgnoreCaseAndActivatedIsTrue(email)
                .map(user -> {
                    boolean hasValidKey = user.getResetKey() != null &&
                            user.getResetDate() != null &&
                            user.getResetDate().isAfter(Instant.now().minus(30, ChronoUnit.MINUTES));

                    if (hasValidKey) {
                        log.debug("Reusing existing reset key {} for user {}", user.getResetKey(), email);
                    } else {
                        user.setResetKey(RandomUtil.generateKey());
                        user.setResetDate(Instant.now());
                        log.debug("Generated new reset key for user {}: {}", email, user.getResetKey());
                    }

                    userRepository.save(user);
                    return user;
                });
    }

    /**
     * Completes password reset process for a user.
     * <p>
     * Resets password if the reset key is valid and not expired.
     *
     * @param key         Password reset key
     * @param newPassword New password to set
     */
    public Optional<User> completePasswordReset(String key, String newPassword) {
        log.debug("Complete User password reset with key {}", key);
        return userRepository
                .findOneByResetKey(key)
                .filter(user -> user.getResetDate().isAfter(Instant.now().minus(30, ChronoUnit.MINUTES)))
                .map(user -> {
                    user.setPassword(passwordEncoder.encode(newPassword));
                    user.setResetKey(null);
                    user.setResetDate(null);
                    return user;
                })
                .map(userRepository::save);
    }

    /**
     * Validates a JWT token's integrity and expiration.
     *
     * <p>
     * This method provides a safe way to check token validity with:
     * <ul>
     * <li>Exception handling for token validation</li>
     * <li>Graceful failure without throwing exceptions</li>
     * </ul>
     *
     * @param token The JWT token to validate
     * @return boolean indicating whether the token is valid
     *
     * @see JwtUtil
     */
    public boolean validateToken(String token) {
        try {
            // Attempt to validate the token
            jwtUtil.validateToken(token);
            return true;
        } catch (JwtException e) {
            // Log the validation failure (optional, depends on logging strategy)
            log.debug("Token validation failed: {}", e.getMessage());
            return false;
        }
    }

    /**
     * Handles contact support messages by saving them to the database.
     *
     * <p>
     * This method performs the following operations:
     * <ul>
     * <li>Logs the incoming contact message for debugging</li>
     * <li>Creates a new ContactMessage entity with the provided details</li>
     * <li>Sets the status to NEW and timestamps the creation time</li>
     * <li>Saves the ContactMessage to the database using the repository</li>
     * </ul>
     *
     * @param name    The name of the user contacting support (optional)
     * @param email   The email address of the user contacting support (optional)
     * @param subject The subject of the support message
     * @param message The body of the support message
     */
    public void contactSupport(String name, String email, String subject, String message) {
        log.debug("Received contact support message from {}: {}", email, subject);
        ContactMessage contactMessage = new ContactMessage();
        contactMessage.setName(name);
        contactMessage.setEmail(email);
        contactMessage.setSubject(subject);
        contactMessage.setMessage(message);
        contactMessage.setSentAt(Instant.now());
        contactMessage.setStatus(ContactMessage.ContactStatus.NEW);
        contactMessageRepository.save(contactMessage);
    }

}
