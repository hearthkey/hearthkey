/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Status_Database_UnavailableInputs */

const en_status_database_unavailable = /** @type {(inputs: Status_Database_UnavailableInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`unavailable`)
};

const en_xa2_status_database_unavailable = /** @type {(inputs: Status_Database_UnavailableInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[ùñàѵàìłàƀłè ъеz ïṅ]`)
};

/**
* | output |
* | --- |
* | "unavailable" |
*
* @param {Status_Database_UnavailableInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const status_database_unavailable = /** @type {((inputs?: Status_Database_UnavailableInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Status_Database_UnavailableInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_status_database_unavailable(inputs)
	return en_status_database_unavailable(inputs)
});