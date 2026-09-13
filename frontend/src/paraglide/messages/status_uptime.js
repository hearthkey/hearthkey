/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Status_UptimeInputs */

const en_status_uptime = /** @type {(inputs: Status_UptimeInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`Uptime`)
};

const en_xa2_status_uptime = /** @type {(inputs: Status_UptimeInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Ùþťìɱè ъеz]`)
};

/**
* | output |
* | --- |
* | "Uptime" |
*
* @param {Status_UptimeInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const status_uptime = /** @type {((inputs?: Status_UptimeInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Status_UptimeInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_status_uptime(inputs)
	return en_status_uptime(inputs)
});