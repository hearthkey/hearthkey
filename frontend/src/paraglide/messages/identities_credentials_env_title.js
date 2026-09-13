/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Identities_Credentials_Env_TitleInputs */

const en_identities_credentials_env_title = /** @type {(inputs: Identities_Credentials_Env_TitleInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`As environment variables`)
};

const en_xa2_identities_credentials_env_title = /** @type {(inputs: Identities_Credentials_Env_TitleInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Àš èñѵìŕòñɱèñť ѵàŕìàƀłèš ъеz ïṅ ŵóяđš]`)
};

/**
* | output |
* | --- |
* | "As environment variables" |
*
* @param {Identities_Credentials_Env_TitleInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const identities_credentials_env_title = /** @type {((inputs?: Identities_Credentials_Env_TitleInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Identities_Credentials_Env_TitleInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_identities_credentials_env_title(inputs)
	return en_identities_credentials_env_title(inputs)
});