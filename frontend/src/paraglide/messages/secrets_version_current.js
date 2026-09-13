/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Secrets_Version_CurrentInputs */

const en_secrets_version_current = /** @type {(inputs: Secrets_Version_CurrentInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`current`)
};

const en_xa2_secrets_version_current = /** @type {(inputs: Secrets_Version_CurrentInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[çùŕŕèñť ъеz]`)
};

/**
* | output |
* | --- |
* | "current" |
*
* @param {Secrets_Version_CurrentInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const secrets_version_current = /** @type {((inputs?: Secrets_Version_CurrentInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Secrets_Version_CurrentInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_secrets_version_current(inputs)
	return en_secrets_version_current(inputs)
});