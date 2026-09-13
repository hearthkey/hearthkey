/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Secrets_Version_Deleted_UserInputs */

const en_secrets_version_deleted_user = /** @type {(inputs: Secrets_Version_Deleted_UserInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`deleted user`)
};

const en_xa2_secrets_version_deleted_user = /** @type {(inputs: Secrets_Version_Deleted_UserInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[ðèłèťèð ùšèŕ ъеz ïṅ]`)
};

/**
* | output |
* | --- |
* | "deleted user" |
*
* @param {Secrets_Version_Deleted_UserInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const secrets_version_deleted_user = /** @type {((inputs?: Secrets_Version_Deleted_UserInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Secrets_Version_Deleted_UserInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_secrets_version_deleted_user(inputs)
	return en_secrets_version_deleted_user(inputs)
});