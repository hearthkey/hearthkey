/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Shell_Nav_IdentitiesInputs */

const en_shell_nav_identities = /** @type {(inputs: Shell_Nav_IdentitiesInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`Identities`)
};

const en_xa2_shell_nav_identities = /** @type {(inputs: Shell_Nav_IdentitiesInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Ìðèñťìťìèš ъеz ïṅ]`)
};

/**
* | output |
* | --- |
* | "Identities" |
*
* @param {Shell_Nav_IdentitiesInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const shell_nav_identities = /** @type {((inputs?: Shell_Nav_IdentitiesInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Shell_Nav_IdentitiesInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_shell_nav_identities(inputs)
	return en_shell_nav_identities(inputs)
});