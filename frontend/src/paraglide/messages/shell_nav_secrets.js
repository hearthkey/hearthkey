/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Shell_Nav_SecretsInputs */

const en_shell_nav_secrets = /** @type {(inputs: Shell_Nav_SecretsInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`Secrets`)
};

const en_xa2_shell_nav_secrets = /** @type {(inputs: Shell_Nav_SecretsInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Šèçŕèťš ъеz]`)
};

/**
* | output |
* | --- |
* | "Secrets" |
*
* @param {Shell_Nav_SecretsInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const shell_nav_secrets = /** @type {((inputs?: Shell_Nav_SecretsInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Shell_Nav_SecretsInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_shell_nav_secrets(inputs)
	return en_shell_nav_secrets(inputs)
});